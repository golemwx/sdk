package frame

import (
	"context"
	"reflect"
	"time"

	businessregistry "github.com/golemwx/sdk/internal/business"
	"github.com/golemwx/sdk/internal/framework"
	capabilitytype "github.com/golemwx/sdk/types/capability"
	sessiontype "github.com/golemwx/sdk/types/session"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Services 是同一 frame 所有插件共享的业务实现、能力索引及租约集合
//
// 在 frame 启动时构造一次，各插件 Open 复用它，业务实现自行保护共享状态
type Services struct {
	business map[reflect.Type]any // 构造后固定的业务实现
	hub      *framework.Hub       // 连接和租约事实
}

// NewServices 识别传入对象实现的业务接口，一个对象可以实现多个业务
func NewServices(implementations ...any) (*Services, error) {
	services := &Services{business: make(map[reflect.Type]any), hub: framework.New()}
	registrations := businessregistry.Registrations()
	for _, implementation := range implementations {
		value := reflect.ValueOf(implementation)
		if !value.IsValid() || value.Kind() == reflect.Pointer && value.IsNil() {
			return nil, status.Error(codes.InvalidArgument, "业务实现不能为空")
		}
		matched := false
		for _, registration := range registrations {
			if !value.Type().Implements(registration.Interface) {
				continue
			}
			if services.business[registration.Interface] != nil {
				return nil, status.Errorf(codes.AlreadyExists, "业务实现重复：%s", registration.Interface)
			}
			services.business[registration.Interface] = implementation
			matched = true
		}
		if !matched {
			return nil, status.Errorf(codes.InvalidArgument, "对象未实现已支持的业务接口：%T", implementation)
		}
	}
	return services, nil
}

// register 只向反向连接注册 frame 实际提供的微信业务
func (services *Services) register(server *grpc.Server) {
	businessregistry.RegisterServices(server, services.business)
}

// SessionHolder 返回目标的有效租约持有者，有会话的事件消费者应只选择该插件
//
// 不影响观察者和命令路由，群目标使用群联系人 username
func (services *Services) SessionHolder(target string) string {
	return services.hub.Holder(target)
}

// CallCapability 由 Frame 宿主按全局能力名调用共享索引中的唯一提供者
func (services *Services) CallCapability(ctx context.Context, request *capabilitytype.Request) (*capabilitytype.Result, error) {
	if services == nil || services.hub == nil {
		return nil, status.Error(codes.FailedPrecondition, "Frame 服务尚未初始化")
	}
	return services.hub.CallHost(ctx, request)
}

// boundServices 将框架能力绑定到实际连接，RPC 不接受调用者填写身份
type boundServices struct {
	services *Services // 同部署服务集合
	owner    string    // 当前连接所属插件
}

// Acquire 申请当前插件的联系人租约
func (bound *boundServices) Acquire(ctx context.Context, target string, ttl time.Duration) (*sessiontype.Lease, error) {
	return bound.services.hub.Acquire(ctx, bound.owner, target, ttl)
}

// Renew 只续期当前插件持有的租约
func (bound *boundServices) Renew(ctx context.Context, id string, ttl time.Duration) (*sessiontype.Lease, error) {
	return bound.services.hub.Renew(ctx, bound.owner, id, ttl)
}

// Release 只释放当前插件持有的租约
func (bound *boundServices) Release(ctx context.Context, id string) error {
	return bound.services.hub.Release(ctx, bound.owner, id)
}

// Call 由共享索引选择唯一提供者
func (bound *boundServices) Call(ctx context.Context, request *capabilitytype.Request) (*capabilitytype.Result, error) {
	return bound.services.hub.Call(ctx, bound.owner, request)
}
