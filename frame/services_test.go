package frame

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/golemwx/sdk/internal/fault"
	"github.com/golemwx/sdk/internal/framework"
	capabilitytype "github.com/golemwx/sdk/types/capability"
	cdntype "github.com/golemwx/sdk/types/cdn"
	messagetype "github.com/golemwx/sdk/types/message"
	plugintype "github.com/golemwx/sdk/types/plugin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// serviceFixture 实现一个业务，验证按接口自动装配
type serviceFixture struct{}

// Send 提供可被识别的公开接口
func (fixture *serviceFixture) Send(ctx context.Context, message *messagetype.Message) (*messagetype.Receipt, error) {
	return &messagetype.Receipt{}, nil
}

// Revoke 补全公开消息接口
func (fixture *serviceFixture) Revoke(ctx context.Context, target string, id uint64) error {
	return nil
}

// cdnServiceFixture 实现 CDN 上传能力以验证共享服务装配
type cdnServiceFixture struct{}

// UploadFile 消费完测试文件流并返回结果
func (fixture *cdnServiceFixture) UploadFile(ctx context.Context, metadata *cdntype.FileUploadMetadata, source io.Reader) (*cdntype.FileUploadResult, error) {
	if _, err := io.Copy(io.Discard, source); err != nil {
		return nil, err
	}
	return &cdntype.FileUploadResult{Media: &messagetype.Media{}}, nil
}

// UploadImage 消费完测试图片流并返回结果
func (fixture *cdnServiceFixture) UploadImage(ctx context.Context, metadata *cdntype.ImageUploadMetadata, source io.Reader) (*cdntype.ImageUploadResult, error) {
	if _, err := io.Copy(io.Discard, source); err != nil {
		return nil, err
	}
	return &cdntype.ImageUploadResult{Media: &messagetype.Media{}}, nil
}

// UploadVideo 消费完测试视频和封面流并返回结果
func (fixture *cdnServiceFixture) UploadVideo(ctx context.Context, metadata *cdntype.VideoUploadMetadata, source, thumbnail io.Reader) (*cdntype.VideoUploadResult, error) {
	if _, err := io.Copy(io.Discard, source); err != nil {
		return nil, err
	}
	if thumbnail != nil {
		if _, err := io.Copy(io.Discard, thumbnail); err != nil {
			return nil, err
		}
	}
	return &cdntype.VideoUploadResult{Media: &messagetype.Media{}}, nil
}

// UploadMomentsImage 消费测试朋友圈图片流
func (fixture *cdnServiceFixture) UploadMomentsImage(ctx context.Context, metadata *cdntype.MomentsImageUploadMetadata, source io.Reader) (*cdntype.MomentsImageUploadResult, error) {
	if _, err := io.Copy(io.Discard, source); err != nil {
		return nil, err
	}
	return &cdntype.MomentsImageUploadResult{Media: &messagetype.Media{FileID: "moments-image"}}, nil
}

// UploadMomentsVideo 消费测试朋友圈视频及可选封面流
func (fixture *cdnServiceFixture) UploadMomentsVideo(ctx context.Context, metadata *cdntype.MomentsVideoUploadMetadata, source, thumbnail io.Reader) (*cdntype.MomentsVideoUploadResult, error) {
	if _, err := io.Copy(io.Discard, source); err != nil {
		return nil, err
	}
	if thumbnail != nil {
		if _, err := io.Copy(io.Discard, thumbnail); err != nil {
			return nil, err
		}
	}
	return &cdntype.MomentsVideoUploadResult{Media: &messagetype.Media{FileID: "moments-video"}}, nil
}

// DownloadImage 返回测试图片流
func (fixture *cdnServiceFixture) DownloadImage(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(nil)), nil
}

// DownloadVideo 返回测试视频流
func (fixture *cdnServiceFixture) DownloadVideo(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(nil)), nil
}

// DownloadVideoCover 返回测试封面流
func (fixture *cdnServiceFixture) DownloadVideoCover(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(nil)), nil
}

// DownloadFile 返回测试文件流
func (fixture *cdnServiceFixture) DownloadFile(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(nil)), nil
}

// TestServiceAssembly 验证重复、未知和空实现不能被静默装配
func TestServiceAssembly(test *testing.T) {
	if _, err := NewServices(&serviceFixture{}, &cdnServiceFixture{}); err != nil {
		test.Fatal(err)
	}
	if _, err := NewServices(&serviceFixture{}, &serviceFixture{}); status.Code(err) != codes.AlreadyExists {
		test.Fatalf("重复业务必须报错：%v", err)
	}
	var empty *serviceFixture
	for _, value := range []any{empty, nil, struct{}{}} {
		if _, err := NewServices(value); status.Code(err) != codes.InvalidArgument {
			test.Fatalf("不能接受未知或空业务：%v", err)
		}
	}
}

// TestSubscriptionFiltering 验证未订阅事件不访问任何 RPC 连接
func TestSubscriptionFiltering(test *testing.T) {
	client := &Client{}
	if err := client.Observe(context.Background(), nil); err != nil {
		test.Fatal(err)
	}
	if handled, err := client.Consume(context.Background(), nil); handled || err != nil {
		test.Fatalf("未订阅无需 RPC：%v %v", handled, err)
	}
}

// TestCanceledControlPreservesRouting 验证取消的控制调用不更改路由或租约
func TestCanceledControlPreservesRouting(test *testing.T) {
	services, err := NewServices()
	if err != nil {
		test.Fatal(err)
	}
	descriptor := &plugintype.Descriptor{Metadata: &plugintype.Metadata{ID: "cancelled-control"}}
	if err := services.hub.Register(&framework.Peer{Descriptor: descriptor, Context: context.Background()}); err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { services.hub.Remove(descriptor.Metadata.ID) })
	services.hub.SetActive(descriptor.Metadata.ID, true)
	if _, err := services.hub.Acquire(context.Background(), descriptor.Metadata.ID, "room", time.Hour); err != nil {
		test.Fatal(err)
	}
	client := &Client{services: services, descriptor: descriptor}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	operations := []struct {
		name string       // 操作名称
		run  func() error // 控制操作
	}{
		{name: "enable", run: func() error { return client.Enable(ctx) }},
		{name: "disable", run: func() error { return client.Disable(ctx) }},
		{name: "unload", run: func() error { return client.Unload(ctx) }},
		{name: "apply config", run: func() error { return client.ApplyConfig(ctx, nil) }},
	}
	for _, operation := range operations {
		test.Run(operation.name, func(test *testing.T) {
			if err := operation.run(); err == nil {
				test.Fatal("已取消的控制调用应返回错误")
			}
			if !services.hub.Active(descriptor.Metadata.ID) || services.SessionHolder("room") != descriptor.Metadata.ID {
				test.Fatal("未发送 RPC 的调用不能关闭路由或撤销租约")
			}
		})
	}
}

// TestHostCallsSharedCapability 验证宿主通过 Services 使用插件共享能力索引
func TestHostCallsSharedCapability(test *testing.T) {
	services, err := NewServices()
	if err != nil {
		test.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	descriptor := &plugintype.Descriptor{
		Metadata:     &plugintype.Metadata{ID: "render"},
		Capabilities: []*capabilitytype.Spec{{Name: "render.image.text"}},
	}
	peer := &framework.Peer{
		Descriptor: descriptor,
		Context:    ctx,
		Call: func(_ context.Context, request *capabilitytype.Request) (*capabilitytype.Result, error) {
			if request.GetName() != "render.image.text" || request.GetFormat() != "application/json" {
				test.Fatalf("能力请求 = %+v", request)
			}
			return &capabilitytype.Result{Format: "image/png", Payload: []byte("png")}, nil
		},
	}
	if err := services.hub.Register(peer); err != nil {
		test.Fatal(err)
	}
	test.Cleanup(func() { services.hub.Remove(descriptor.GetMetadata().GetID()) })
	services.hub.SetActive(descriptor.GetMetadata().GetID(), true)

	result, err := services.CallCapability(context.Background(), &capabilitytype.Request{
		Name: "render.image.text", Format: "application/json", Payload: []byte(`{"text":"help"}`),
	})
	if err != nil || result.GetFormat() != "image/png" || string(result.GetPayload()) != "png" {
		test.Fatalf("CallCapability() = %+v, %v", result, err)
	}
	if _, err := (*Services)(nil).CallCapability(context.Background(), &capabilitytype.Request{}); status.Code(err) != codes.FailedPrecondition {
		test.Fatalf("未构造 Services 的宿主调用错误 = %v, want FailedPrecondition", err)
	}
}

// TestSaveConfigPanicReleasesPending 验证保存回调 panic 后能够继续提交
func TestSaveConfigPanicReleasesPending(test *testing.T) {
	var attempts int
	client := &Client{updates: make(chan []byte, 1), callbacks: Callbacks{SaveConfig: func(context.Context, []byte) error {
		attempts++
		if attempts == 1 {
			panic("保存失败")
		}
		return nil
	}}}
	if err := fault.Protect("test.save_config", func() error { return client.saveConfig(context.Background(), []byte("first")) }); err == nil {
		test.Fatal("保存回调 panic 应转换成错误")
	}
	if err := client.saveConfig(context.Background(), []byte("second")); err != nil {
		test.Fatalf("panic 后应允许后续保存：%v", err)
	}
	if got := string(<-client.updates); got != "second" {
		test.Fatalf("错误候选不能排队：%s", got)
	}
}
