// Package business 维护微信业务能力的双向 RPC 注册信息
package business

import (
	"reflect"
	"slices"

	cdnability "github.com/golemwx/sdk/business/cdn"
	chatroomability "github.com/golemwx/sdk/business/chatroom"
	contactability "github.com/golemwx/sdk/business/contact"
	favoriteability "github.com/golemwx/sdk/business/favorite"
	labelability "github.com/golemwx/sdk/business/label"
	messageability "github.com/golemwx/sdk/business/message"
	miniappability "github.com/golemwx/sdk/business/miniapp"
	momentsability "github.com/golemwx/sdk/business/moments"
	officialability "github.com/golemwx/sdk/business/official"
	paymentability "github.com/golemwx/sdk/business/payment"
	userability "github.com/golemwx/sdk/business/user"
	cdnadapter "github.com/golemwx/sdk/internal/business/cdn"
	chatroomadapter "github.com/golemwx/sdk/internal/business/chatroom"
	contactadapter "github.com/golemwx/sdk/internal/business/contact"
	favoriteadapter "github.com/golemwx/sdk/internal/business/favorite"
	labeladapter "github.com/golemwx/sdk/internal/business/label"
	messageadapter "github.com/golemwx/sdk/internal/business/message"
	miniappadapter "github.com/golemwx/sdk/internal/business/miniapp"
	momentsadapter "github.com/golemwx/sdk/internal/business/moments"
	officialadapter "github.com/golemwx/sdk/internal/business/official"
	paymentadapter "github.com/golemwx/sdk/internal/business/payment"
	useradapter "github.com/golemwx/sdk/internal/business/user"
	"google.golang.org/grpc"
)

// Registration 保存一种微信业务能力的接口类型及双向 RPC 接线
type Registration struct {
	Interface      reflect.Type                       // 插件和 frame 共用的公开业务接口
	NewClient      func(grpc.ClientConnInterface) any // 插件端反向调用客户端
	RegisterServer func(*grpc.Server, any)            // frame 端业务服务注册器
}

var registrations = []Registration{
	{
		Interface: reflect.TypeFor[cdnability.Ability](),
		NewClient: func(connection grpc.ClientConnInterface) any {
			return cdnadapter.NewClient(connection)
		},
		RegisterServer: func(server *grpc.Server, implementation any) {
			cdnadapter.Register(server, implementation.(cdnability.Ability))
		},
	},
	{
		Interface: reflect.TypeFor[messageability.Ability](),
		NewClient: func(connection grpc.ClientConnInterface) any {
			return messageadapter.NewClient(connection)
		},
		RegisterServer: func(server *grpc.Server, implementation any) {
			messageadapter.Register(server, implementation.(messageability.Ability))
		},
	},
	{
		Interface: reflect.TypeFor[contactability.Ability](),
		NewClient: func(connection grpc.ClientConnInterface) any {
			return contactadapter.NewClient(connection)
		},
		RegisterServer: func(server *grpc.Server, implementation any) {
			contactadapter.Register(server, implementation.(contactability.Ability))
		},
	},
	{
		Interface: reflect.TypeFor[chatroomability.Ability](),
		NewClient: func(connection grpc.ClientConnInterface) any {
			return chatroomadapter.NewClient(connection)
		},
		RegisterServer: func(server *grpc.Server, implementation any) {
			chatroomadapter.Register(server, implementation.(chatroomability.Ability))
		},
	},
	{
		Interface: reflect.TypeFor[favoriteability.Ability](),
		NewClient: func(connection grpc.ClientConnInterface) any {
			return favoriteadapter.NewClient(connection)
		},
		RegisterServer: func(server *grpc.Server, implementation any) {
			favoriteadapter.Register(server, implementation.(favoriteability.Ability))
		},
	},
	{
		Interface: reflect.TypeFor[labelability.Ability](),
		NewClient: func(connection grpc.ClientConnInterface) any {
			return labeladapter.NewClient(connection)
		},
		RegisterServer: func(server *grpc.Server, implementation any) {
			labeladapter.Register(server, implementation.(labelability.Ability))
		},
	},
	{
		Interface: reflect.TypeFor[miniappability.Ability](),
		NewClient: func(connection grpc.ClientConnInterface) any {
			return miniappadapter.NewClient(connection)
		},
		RegisterServer: func(server *grpc.Server, implementation any) {
			miniappadapter.Register(server, implementation.(miniappability.Ability))
		},
	},
	{
		Interface: reflect.TypeFor[momentsability.Ability](),
		NewClient: func(connection grpc.ClientConnInterface) any {
			return momentsadapter.NewClient(connection)
		},
		RegisterServer: func(server *grpc.Server, implementation any) {
			momentsadapter.Register(server, implementation.(momentsability.Ability))
		},
	},
	{
		Interface: reflect.TypeFor[officialability.Ability](),
		NewClient: func(connection grpc.ClientConnInterface) any {
			return officialadapter.NewClient(connection)
		},
		RegisterServer: func(server *grpc.Server, implementation any) {
			officialadapter.Register(server, implementation.(officialability.Ability))
		},
	},
	{
		Interface: reflect.TypeFor[paymentability.Ability](),
		NewClient: func(connection grpc.ClientConnInterface) any {
			return paymentadapter.NewClient(connection)
		},
		RegisterServer: func(server *grpc.Server, implementation any) {
			paymentadapter.Register(server, implementation.(paymentability.Ability))
		},
	},
	{
		Interface: reflect.TypeFor[userability.Ability](),
		NewClient: func(connection grpc.ClientConnInterface) any {
			return useradapter.NewClient(connection)
		},
		RegisterServer: func(server *grpc.Server, implementation any) {
			useradapter.Register(server, implementation.(userability.Ability))
		},
	},
}

// Registrations 返回不可变业务注册表的副本
func Registrations() []Registration {
	return slices.Clone(registrations)
}

// Supports 判断接口类型是否为已注册的微信业务能力
func Supports(target reflect.Type) bool {
	for _, registration := range registrations {
		if registration.Interface == target {
			return true
		}
	}
	return false
}

// NewClients 为插件建立所有已注册的微信业务客户端
func NewClients(connection grpc.ClientConnInterface) map[reflect.Type]any {
	clients := make(map[reflect.Type]any, len(registrations))
	for _, registration := range registrations {
		clients[registration.Interface] = registration.NewClient(connection)
	}
	return clients
}

// RegisterServices 为当前 frame 连接注册实际提供的微信业务
func RegisterServices(server *grpc.Server, implementations map[reflect.Type]any) {
	for _, registration := range registrations {
		if implementation := implementations[registration.Interface]; implementation != nil {
			registration.RegisterServer(server, implementation)
		}
	}
}
