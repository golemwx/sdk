// Package frame 适配 frame 提供的反向管理服务
package frame

import (
	"context"

	framerpc "github.com/golemwx/sdk/internal/rpc/frame"
	"google.golang.org/grpc"
)

// configServer 为一个插件连接绑定自己的保存通道
type configServer struct {
	framerpc.UnimplementedConfigServiceServer                                     // 服务基础实现
	save                                      func(context.Context, []byte) error // 只修改本插件配置的保存闭包
}

// RegisterConfig 注册实例专属保存入口
func RegisterConfig(target *grpc.Server, save func(context.Context, []byte) error) {
	framerpc.RegisterConfigServiceServer(target, &configServer{save: save})
}

// Save 转交完整配置段，不接受任意插件 ID 或路径
func (server *configServer) Save(ctx context.Context, request *framerpc.SaveRequest) (*framerpc.SaveResponse, error) {
	return &framerpc.SaveResponse{}, server.save(ctx, request.GetData())
}
