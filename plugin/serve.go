package plugin

import (
	"context"
	"reflect"

	capabilityability "github.com/golemwx/sdk/capability"
	businessregistry "github.com/golemwx/sdk/internal/business"
	callerclient "github.com/golemwx/sdk/internal/capability"
	"github.com/golemwx/sdk/internal/logging"
	pluginserver "github.com/golemwx/sdk/internal/plugin"
	framerpc "github.com/golemwx/sdk/internal/rpc/frame"
	sessionclient "github.com/golemwx/sdk/internal/session"
	"github.com/golemwx/sdk/internal/transport"
	sessionability "github.com/golemwx/sdk/session"
	goplugin "github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"
)

// Serve 检查声明、获取实例锁并运行插件通信，启动失败时返回错误
//
// 插件 main 必须记录返回的启动错误并以非零状态退出
func Serve(instance Plugin) error {
	runtime, err := newRuntime(instance)
	if err != nil {
		return err
	}
	lock, err := transport.AcquireLock(runtime.descriptor.Metadata.ID)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	defer func() {
		if runtime.connection.closer != nil {
			_ = runtime.connection.closer.Close()
		}
	}()
	logger := logging.Setup(runtime.descriptor.Metadata.ID, runtime.descriptor.Metadata.Name)
	goplugin.Serve(&goplugin.ServeConfig{
		HandshakeConfig: transport.Handshake(),
		GRPCServer:      transport.Server,
		Logger:          logger,
		Plugins: transport.PluginSet(func(broker *goplugin.GRPCBroker, server *grpc.Server) error {
			runtime.connect = func(ctx context.Context, brokerID uint32) (bindings, error) {
				connection, err := broker.DialWithOptions(brokerID, transport.DialOptions()...)
				if err != nil {
					return bindings{}, err
				}
				config := framerpc.NewConfigServiceClient(connection)
				abilities := businessregistry.NewClients(connection)
				abilities[reflect.TypeFor[sessionability.Ability]()] = sessionclient.NewClient(connection)
				abilities[reflect.TypeFor[capabilityability.Ability]()] = callerclient.NewClient(connection)
				return bindings{
					abilities: abilities,
					closer:    connection,
					save: func(ctx context.Context, data []byte) error {
						_, err := config.Save(ctx, &framerpc.SaveRequest{Data: data})
						return err
					}}, nil
			}
			pluginserver.Register(server, runtime)
			return nil
		}),
	})
	return nil
}
