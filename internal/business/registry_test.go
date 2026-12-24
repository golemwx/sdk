package business

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	favoriteability "github.com/golemwx/sdk/business/favorite"
	labelability "github.com/golemwx/sdk/business/label"
	miniappability "github.com/golemwx/sdk/business/miniapp"
	momentsability "github.com/golemwx/sdk/business/moments"
	officialability "github.com/golemwx/sdk/business/official"
	paymentability "github.com/golemwx/sdk/business/payment"
	userability "github.com/golemwx/sdk/business/user"
	"google.golang.org/grpc"
)

// TestRegistryClients 验证注册表中每个业务类型都有可注入的客户端
func TestRegistryClients(test *testing.T) {
	registrations := Registrations()
	clients := NewClients(nil)
	seen := make(map[reflect.Type]bool, len(registrations))
	for _, registration := range registrations {
		if registration.Interface == nil || registration.NewClient == nil || registration.RegisterServer == nil {
			test.Fatalf("业务注册信息不完整：%+v", registration)
		}
		if seen[registration.Interface] {
			test.Fatalf("业务接口重复注册：%s", registration.Interface)
		}
		seen[registration.Interface] = true

		client, exists := clients[registration.Interface]
		if !exists || client == nil || !reflect.TypeOf(client).Implements(registration.Interface) {
			test.Fatalf("客户端未实现注册接口 %s：%T", registration.Interface, client)
		}
		if !Supports(registration.Interface) {
			test.Fatalf("注册表未识别自身接口：%s", registration.Interface)
		}
	}
	if len(clients) != len(registrations) {
		test.Fatalf("客户端数量 %d 与注册数量 %d 不匹配", len(clients), len(registrations))
	}
}

// TestRegistrationsReturnsCopy 验证调用方不能改写共享注册表
func TestRegistrationsReturnsCopy(test *testing.T) {
	original := Registrations()
	if len(original) == 0 {
		test.Fatal("业务注册表不能为空")
	}
	Registrations()[0] = Registration{}
	if current := Registrations()[0].Interface; current != original[0].Interface {
		test.Fatalf("修改副本影响了内部注册信息：%v", current)
	}
}

// TestRegistryExcludesInternalServices 验证注册表不暴露登录、同步和上报服务
func TestRegistryExcludesInternalServices(test *testing.T) {
	registrations := Registrations()
	if len(registrations) != 11 {
		test.Fatalf("公开业务注册数量应为 11，实际为 %d", len(registrations))
	}
	forbidden := []string{"/business/login", "/business/sync", "/business/report"}
	for _, registration := range registrations {
		path := registration.Interface.PkgPath()
		if slices.ContainsFunc(forbidden, func(part string) bool { return strings.HasSuffix(path, part) }) {
			test.Fatalf("注册表暴露了内部服务：%s", path)
		}
	}
}

// TestRegistryRegistersBusinessServices 验证 frame 注册表发布全部公开业务 RPC 服务
func TestRegistryRegistersBusinessServices(test *testing.T) {
	server := grpc.NewServer()
	defer server.Stop()
	RegisterServices(server, map[reflect.Type]any{
		reflect.TypeFor[favoriteability.Ability](): struct{ favoriteability.Ability }{},
		reflect.TypeFor[labelability.Ability]():    struct{ labelability.Ability }{},
		reflect.TypeFor[miniappability.Ability]():  struct{ miniappability.Ability }{},
		reflect.TypeFor[momentsability.Ability]():  struct{ momentsability.Ability }{},
		reflect.TypeFor[officialability.Ability](): struct{ officialability.Ability }{},
		reflect.TypeFor[paymentability.Ability]():  struct{ paymentability.Ability }{},
		reflect.TypeFor[userability.Ability]():     struct{ userability.Ability }{},
	})

	services := server.GetServiceInfo()
	for _, name := range []string{
		"rpc.favorite.Service",
		"rpc.label.Service",
		"rpc.miniapp.Service",
		"rpc.moments.Service",
		"rpc.official.Service",
		"rpc.payment.Service",
		"rpc.user.Service",
	} {
		if _, exists := services[name]; !exists {
			test.Errorf("注册表未注册业务服务 %q", name)
		}
	}
}
