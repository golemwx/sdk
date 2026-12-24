package user

import (
	"context"
	"net"
	"testing"
	"time"

	userability "github.com/golemwx/sdk/business/user"
	"github.com/golemwx/sdk/internal/transport"
	usertype "github.com/golemwx/sdk/types/user"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// userImplementation 记录当前账号 RPC 参数并返回公开结果
type userImplementation struct {
	calls    []string // 收到的业务调用
	function int32    // 收到的隐私项
	image    []byte   // 收到的头像数据
	missing  bool     // 返回空结果
	nickname *string  // 收到的昵称
	value    int32    // 收到的隐私值
}

// GetProfile 返回当前账号资料
func (implementation *userImplementation) GetProfile(ctx context.Context) (*usertype.ProfileResult, error) {
	implementation.calls = append(implementation.calls, "GetProfile")
	if implementation.missing {
		return nil, nil
	}
	return &usertype.ProfileResult{Profile: &usertype.Profile{Username: "self", Nickname: "nickname"}}, nil
}

// UpdateProfile 返回资料修改结果
func (implementation *userImplementation) UpdateProfile(ctx context.Context, params *usertype.UpdateProfileParams) (*usertype.OperateResult, error) {
	implementation.calls = append(implementation.calls, "UpdateProfile")
	implementation.nickname = params.Nickname
	return &usertype.OperateResult{Code: 1}, nil
}

// UploadAvatar 返回头像上传结果
func (implementation *userImplementation) UploadAvatar(ctx context.Context, image []byte) (*usertype.UploadAvatarResult, error) {
	implementation.calls = append(implementation.calls, "UploadAvatar")
	implementation.image = image
	return &usertype.UploadAvatarResult{Size: uint32(len(image))}, nil
}

// GetQRCode 返回二维码结果
func (implementation *userImplementation) GetQRCode(ctx context.Context, style uint32) (*usertype.QRCodeResult, error) {
	implementation.calls = append(implementation.calls, "GetQRCode")
	return &usertype.QRCodeResult{Style: style, Image: []byte("qr")}, nil
}

// SetPrivacy 返回隐私设置结果
func (implementation *userImplementation) SetPrivacy(ctx context.Context, function, value int32) (*usertype.OperateResult, error) {
	implementation.calls = append(implementation.calls, "SetPrivacy")
	implementation.function, implementation.value = function, value
	return &usertype.OperateResult{Code: function, Count: uint32(value)}, nil
}

// SetAlias 返回微信号设置结果
func (implementation *userImplementation) SetAlias(ctx context.Context, alias string) (*usertype.SetResult, error) {
	implementation.calls = append(implementation.calls, "SetAlias")
	return &usertype.SetResult{}, nil
}

// GetSafetyInfo 返回安全信息
func (implementation *userImplementation) GetSafetyInfo(ctx context.Context) (*usertype.SafetyInfoResult, error) {
	implementation.calls = append(implementation.calls, "GetSafetyInfo")
	return &usertype.SafetyInfoResult{Info: &usertype.SafetyInfo{Devices: []*usertype.SafetyDevice{{UUID: "device"}}}}, nil
}

// DelSafeDevice 返回安全设备删除结果
func (implementation *userImplementation) DelSafeDevice(ctx context.Context, uuid string) (*usertype.DeleteSafeDeviceResult, error) {
	implementation.calls = append(implementation.calls, "DelSafeDevice")
	return &usertype.DeleteSafeDeviceResult{RestCount: 2}, nil
}

// ReportMotion 返回步数上报结果
func (implementation *userImplementation) ReportMotion(ctx context.Context, deviceID, deviceType string, stepCount int64) (*usertype.MotionResult, error) {
	implementation.calls = append(implementation.calls, "ReportMotion")
	return &usertype.MotionResult{DeviceInfo: &usertype.SportDeviceInfo{StepCount: uint32(stepCount)}}, nil
}

// connectUserService 建立经过真实编解码和错误拦截器的内存连接
func connectUserService(test *testing.T, implementation userability.Ability) *Client {
	test.Helper()
	listener := bufconn.Listen(1 << 20)
	server := transport.Server(nil)
	Register(server, implementation)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	connection, err := grpc.NewClient("passthrough:///user-test",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, address string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}))
	if err != nil {
		server.Stop()
		_ = listener.Close()
		<-done
		test.Fatal(err)
	}
	test.Cleanup(func() {
		_ = connection.Close()
		server.Stop()
		_ = listener.Close()
		<-done
	})
	return NewClient(connection)
}

// TestUserServiceBoundary 验证当前账号能力完整穿过 gRPC 编解码
func TestUserServiceBoundary(test *testing.T) {
	implementation := &userImplementation{}
	client := connectUserService(test, implementation)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	profile, err := client.GetProfile(ctx)
	if err != nil || profile.GetProfile().GetUsername() != "self" {
		test.Fatalf("当前账号资料未传递：%v %v", profile, err)
	}
	nickname := "updated"
	updated, err := client.UpdateProfile(ctx, &usertype.UpdateProfileParams{Nickname: &nickname, Gender: new(int32(1))})
	if err != nil || updated.GetCode() != 1 || implementation.nickname == nil || *implementation.nickname != nickname {
		test.Fatalf("当前账号资料修改未传递：%v %v", updated, err)
	}
	avatar, err := client.UploadAvatar(ctx, []byte("image"))
	if err != nil || avatar.GetSize() != 5 || string(implementation.image) != "image" {
		test.Fatalf("当前账号头像上传未传递：%v %v", avatar, err)
	}
	qrcode, err := client.GetQRCode(ctx, 2)
	if err != nil || qrcode.GetStyle() != 2 || string(qrcode.GetImage()) != "qr" {
		test.Fatalf("当前账号二维码未传递：%v %v", qrcode, err)
	}
	if result, err := client.SetPrivacy(ctx, 7, 11); err != nil ||
		result.GetCode() != 7 || result.GetCount() != 11 ||
		implementation.function != 7 || implementation.value != 11 {
		test.Fatalf("当前账号隐私设置未传递：%v %v", result, err)
	}
	if result, err := client.SetAlias(ctx, "alias"); err != nil || result == nil {
		test.Fatalf("当前账号微信号设置未传递：%v %v", result, err)
	}
	safety, err := client.GetSafetyInfo(ctx)
	if err != nil || safety.GetInfo().GetDevices()[0].GetUUID() != "device" {
		test.Fatalf("当前账号安全信息未传递：%v %v", safety, err)
	}
	if result, err := client.DelSafeDevice(ctx, "device"); err != nil || result.GetRestCount() != 2 {
		test.Fatalf("安全设备删除结果未传递：%v %v", result, err)
	}
	if result, err := client.ReportMotion(ctx, "device", "phone", 12); err != nil || result.GetDeviceInfo().GetStepCount() != 12 {
		test.Fatalf("运动步数上报结果未传递：%v %v", result, err)
	}
	if len(implementation.calls) != 9 {
		test.Fatalf("当前账号业务方法未全部调用：%v", implementation.calls)
	}
}

// TestUserSetPrivacyArgumentOrder 验证隐私设置的两个整型参数不会对调
func TestUserSetPrivacyArgumentOrder(test *testing.T) {
	implementation := &userImplementation{}
	client := connectUserService(test, implementation)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for _, scenario := range []struct {
		function int32 // 隐私项
		value    int32 // 隐私值
	}{
		{function: 2, value: 9},
		{function: 9, value: 2},
	} {
		result, err := client.SetPrivacy(ctx, scenario.function, scenario.value)
		if err != nil || result.GetCode() != scenario.function || result.GetCount() != uint32(scenario.value) ||
			implementation.function != scenario.function || implementation.value != scenario.value {
			test.Fatalf("当前账号隐私设置参数顺序未保持：function=%d value=%d result=%v err=%v 收到=(%d,%d)",
				scenario.function, scenario.value, result, err, implementation.function, implementation.value)
		}
	}
}

// TestUserClientContext 验证全部当前账号入口拒绝空上下文和空参数
func TestUserClientContext(test *testing.T) {
	client := &Client{}
	operations := []func() error{
		func() error { _, err := client.GetProfile(nil); return err },
		func() error { _, err := client.UpdateProfile(nil, &usertype.UpdateProfileParams{}); return err },
		func() error { _, err := client.UploadAvatar(nil, nil); return err },
		func() error { _, err := client.GetQRCode(nil, 0); return err },
		func() error { _, err := client.SetPrivacy(nil, 0, 0); return err },
		func() error { _, err := client.SetAlias(nil, ""); return err },
		func() error { _, err := client.GetSafetyInfo(nil); return err },
		func() error { _, err := client.DelSafeDevice(nil, ""); return err },
		func() error { _, err := client.ReportMotion(nil, "", "", 0); return err },
	}
	for _, call := range operations {
		if err := call(); err == nil {
			test.Fatal("当前账号入口必须拒绝空上下文")
		}
	}
	if _, err := client.UpdateProfile(context.Background(), nil); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("空资料修改参数应返回 InvalidArgument：%v", err)
	}
}

// TestUserMissingResult 验证下游空结果不会冒充成功
func TestUserMissingResult(test *testing.T) {
	client := connectUserService(test, &userImplementation{missing: true})
	if _, err := client.GetProfile(context.Background()); status.Code(err) != codes.Internal {
		test.Fatalf("空账号资料应返回 Internal：%v", err)
	}
}
