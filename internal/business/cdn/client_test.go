package cdn

import (
	"bytes"
	"context"
	"io"
	"net"
	"testing"
	"time"

	cdnrpc "github.com/golemwx/sdk/internal/rpc/cdn"
	"github.com/golemwx/sdk/internal/transport"
	cdntype "github.com/golemwx/sdk/types/cdn"
	messagetype "github.com/golemwx/sdk/types/message"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
)

// connectCDNService 建立经过真实编解码和错误拦截器的内存连接
func connectCDNService(test *testing.T, register func(*grpc.Server)) *Client {
	test.Helper()
	listener := bufconn.Listen(1 << 20)
	server := transport.Server(nil)
	register(server)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	connection, err := grpc.NewClient("passthrough:///cdn-test",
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

// cdnImplementation 提供三种上传接口的边界测试实现
type cdnImplementation struct {
	fileMetadata         *cdntype.FileUploadMetadata         // 收到的文件元数据
	imageMetadata        *cdntype.ImageUploadMetadata        // 收到的图片元数据
	videoMetadata        *cdntype.VideoUploadMetadata        // 收到的视频元数据
	momentsImageMetadata *cdntype.MomentsImageUploadMetadata // 收到的朋友圈图片元数据
	momentsVideoMetadata *cdntype.MomentsVideoUploadMetadata // 收到的朋友圈视频元数据
	downloadMetadata     *cdntype.DownloadMetadata           // 收到的下载媒体信息
	downloadMethod       string                              // 调用的下载类型
	mediaSize            int64                               // 正文数据大小
	thumbSize            int64                               // 封面数据大小
	omitThumb            bool                                // 是否模拟 CDN 未返回缩略图
}

// UploadFile 消费完整文件流并返回文件媒体
func (implementation *cdnImplementation) UploadFile(ctx context.Context, metadata *cdntype.FileUploadMetadata, source io.Reader) (*cdntype.FileUploadResult, error) {
	size, err := io.Copy(io.Discard, source)
	if err != nil {
		return nil, err
	}
	implementation.fileMetadata = metadata
	implementation.mediaSize = size
	return &cdntype.FileUploadResult{Media: &messagetype.Media{FileID: "file-id", Size: size, AesKey: "file-key"}}, nil
}

// UploadImage 消费完整图片流并返回正文和缩略图
func (implementation *cdnImplementation) UploadImage(ctx context.Context, metadata *cdntype.ImageUploadMetadata, source io.Reader) (*cdntype.ImageUploadResult, error) {
	size, err := io.Copy(io.Discard, source)
	if err != nil {
		return nil, err
	}
	implementation.imageMetadata = metadata
	implementation.mediaSize = size
	result := &cdntype.ImageUploadResult{
		Media:    &messagetype.Media{FileID: "image-id", Size: size, AesKey: "image-key", Width: 640, Height: 480},
		HitMd5:   true,
		NewMsgID: 18446744073709551615,
	}
	if !implementation.omitThumb {
		result.Thumb = &messagetype.Media{FileID: "image-thumb-id", Size: 128, AesKey: "image-thumb-key", Width: 160, Height: 120}
	}
	return result, nil
}

// UploadVideo 消费完整视频及封面流并返回视频元数据
func (implementation *cdnImplementation) UploadVideo(ctx context.Context, metadata *cdntype.VideoUploadMetadata, source, thumbnail io.Reader) (*cdntype.VideoUploadResult, error) {
	size, err := io.Copy(io.Discard, source)
	if err != nil {
		return nil, err
	}
	var thumbSize int64
	if thumbnail != nil {
		thumbSize, err = io.Copy(io.Discard, thumbnail)
		if err != nil {
			return nil, err
		}
	}
	implementation.videoMetadata = metadata
	implementation.mediaSize = size
	implementation.thumbSize = thumbSize
	result := &cdntype.VideoUploadResult{
		Media:    &messagetype.Media{FileID: "video-id", Size: size, AesKey: "video-key", VideoFileID: "video-extra-id"},
		Duration: 1.5,
		NewMsgID: 18446744073709551614,
	}
	if !implementation.omitThumb {
		result.Thumb = &messagetype.Media{FileID: "video-thumb-id", Size: thumbSize, AesKey: "video-thumb-key"}
	}
	return result, nil
}

// UploadMomentsImage 消费完整朋友圈图片流并返回发布所需的 URL
func (implementation *cdnImplementation) UploadMomentsImage(ctx context.Context, metadata *cdntype.MomentsImageUploadMetadata, source io.Reader) (*cdntype.MomentsImageUploadResult, error) {
	size, err := io.Copy(io.Discard, source)
	if err != nil {
		return nil, err
	}
	implementation.momentsImageMetadata = metadata
	implementation.mediaSize = size
	return &cdntype.MomentsImageUploadResult{
		Media: &messagetype.Media{FileID: "https://cdn.example/moments-image", AesKey: "moments-image-key", MD5: "image-md5", Size: size, Width: 640, Height: 480},
		Thumb: &messagetype.Media{FileID: "https://cdn.example/moments-thumb"},
	}, nil
}

// UploadMomentsVideo 消费完整朋友圈视频及可选封面流
func (implementation *cdnImplementation) UploadMomentsVideo(ctx context.Context, metadata *cdntype.MomentsVideoUploadMetadata, source, thumbnail io.Reader) (*cdntype.MomentsVideoUploadResult, error) {
	size, err := io.Copy(io.Discard, source)
	if err != nil {
		return nil, err
	}
	var thumbSize int64
	if thumbnail != nil {
		thumbSize, err = io.Copy(io.Discard, thumbnail)
		if err != nil {
			return nil, err
		}
	}
	implementation.momentsVideoMetadata = metadata
	implementation.mediaSize = size
	implementation.thumbSize = thumbSize
	return &cdntype.MomentsVideoUploadResult{
		Media:    &messagetype.Media{FileID: "https://cdn.example/moments-video", AesKey: "moments-video-key", VideoFileID: "moments-video-id", MD5: "video-md5", Size: size, Width: 640, Height: 360},
		Thumb:    &messagetype.Media{FileID: "https://cdn.example/moments-video-thumb"},
		Duration: 12.5,
	}, nil
}

// DownloadImage 返回测试图片流并记录请求媒体
func (implementation *cdnImplementation) DownloadImage(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	return implementation.download("image", metadata)
}

// DownloadVideo 返回测试视频流并记录请求媒体
func (implementation *cdnImplementation) DownloadVideo(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	return implementation.download("video", metadata)
}

// DownloadVideoCover 返回测试封面流并记录请求媒体
func (implementation *cdnImplementation) DownloadVideoCover(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	return implementation.download("video_cover", metadata)
}

// DownloadFile 返回测试文件流并记录请求媒体
func (implementation *cdnImplementation) DownloadFile(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	return implementation.download("file", metadata)
}

// download 构造测试下载流
func (implementation *cdnImplementation) download(method string, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	implementation.downloadMethod = method
	implementation.downloadMetadata = metadata
	return io.NopCloser(bytes.NewReader(bytes.Repeat([]byte(method+":"), uploadChunkSize/4))), nil
}

// TestUploadFileStreaming 验证文件按小于 gRPC 默认限制的数据块完整上传
func TestUploadFileStreaming(test *testing.T) {
	implementation := &cdnImplementation{}
	client := connectCDNService(test, func(target *grpc.Server) { Register(target, implementation) })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	content := bytes.Repeat([]byte("x"), 5*1024*1024+uploadChunkSize)
	metadata := &cdntype.FileUploadMetadata{Name: "archive.zip", ContentType: "application/zip", Size: int64(len(content))}
	result, err := client.UploadFile(ctx, metadata, bytes.NewReader(content))
	if err != nil {
		test.Fatal(err)
	}
	if result.GetMedia().GetFileID() != "file-id" || result.GetMedia().GetSize() != int64(len(content)) {
		test.Fatalf("文件媒体引用或大小错误：%v", result)
	}
	if implementation.fileMetadata.GetName() != metadata.GetName() || implementation.mediaSize != int64(len(content)) {
		test.Fatalf("文件元数据或实际大小错误：%v %d", implementation.fileMetadata, implementation.mediaSize)
	}
	item := &messagetype.RecordItem{Message: &messagetype.Message{Data: &messagetype.Message_File{
		File: &messagetype.File{Media: result.GetMedia()},
	}}}
	message := &messagetype.Message{Data: &messagetype.Message_Record{Record: &messagetype.Record{Items: []*messagetype.RecordItem{item}}}}
	encoded, err := proto.Marshal(message)
	if err != nil {
		test.Fatal(err)
	}
	decoded := &messagetype.Message{}
	if err := proto.Unmarshal(encoded, decoded); err != nil {
		test.Fatal(err)
	}
	if decoded.GetRecord().GetItems()[0].GetMessage().GetFile().GetMedia().GetFileID() != "file-id" {
		test.Fatalf("上传文件媒体不能嵌入聊天记录：%v", decoded)
	}
}

// TestUploadImageRecordPurpose 验证图片记录用途的结果可嵌入笔记和聊天记录
func TestUploadImageRecordPurpose(test *testing.T) {
	implementation := &cdnImplementation{}
	client := connectCDNService(test, func(target *grpc.Server) { Register(target, implementation) })
	metadata := &cdntype.ImageUploadMetadata{Purpose: cdntype.UploadPurposeRecord, ContentType: "image/jpeg", Size: 3}
	result, err := client.UploadImage(context.Background(), metadata, bytes.NewReader([]byte("img")))
	if err != nil {
		test.Fatal(err)
	}
	if implementation.imageMetadata.GetPurpose() != cdntype.UploadPurposeRecord || result.GetThumb().GetFileID() != "image-thumb-id" || !result.GetHitMd5() || result.GetNewMsgID() != 18446744073709551615 {
		test.Fatalf("记录用途或图片上传结果不完整：%v %v", implementation.imageMetadata, result)
	}

	item := &messagetype.RecordItem{Message: &messagetype.Message{Data: &messagetype.Message_Image{
		Image: &messagetype.Image{Media: result.GetMedia(), Thumb: result.GetThumb()},
	}}}
	contents := &messagetype.Message{Data: &messagetype.Message_Record{Record: &messagetype.Record{Items: []*messagetype.RecordItem{item}}}}
	note := &messagetype.Note{Items: []*messagetype.RecordItem{item}}
	for _, message := range []*messagetype.Message{contents, {Data: &messagetype.Message_Note{Note: note}}} {
		encoded, err := proto.Marshal(message)
		if err != nil {
			test.Fatal(err)
		}
		decoded := &messagetype.Message{}
		if err := proto.Unmarshal(encoded, decoded); err != nil {
			test.Fatal(err)
		}
		var media *messagetype.Media
		switch payload := decoded.GetData().(type) {
		case *messagetype.Message_Record:
			media = payload.Record.GetItems()[0].GetMessage().GetImage().GetMedia()
		case *messagetype.Message_Note:
			media = payload.Note.GetItems()[0].GetMessage().GetImage().GetMedia()
		}
		if media.GetFileID() != "image-id" {
			test.Fatalf("上传图片不能在笔记或聊天记录中往返：%v", decoded)
		}
	}
}

// TestUploadVideoRecordPurpose 验证记录用途视频及自定义封面通过独立流上传
func TestUploadVideoRecordPurpose(test *testing.T) {
	implementation := &cdnImplementation{}
	client := connectCDNService(test, func(target *grpc.Server) { Register(target, implementation) })
	content := bytes.Repeat([]byte("v"), 5*1024*1024+uploadChunkSize)
	cover := []byte("jpeg")
	metadata := &cdntype.VideoUploadMetadata{
		Purpose:              cdntype.UploadPurposeRecord,
		ContentType:          "video/mp4",
		Size:                 int64(len(content)),
		ThumbnailSize:        int64(len(cover)),
		ThumbnailContentType: "image/jpeg",
	}
	result, err := client.UploadVideo(context.Background(), metadata, bytes.NewReader(content), bytes.NewReader(cover))
	if err != nil {
		test.Fatal(err)
	}
	if implementation.videoMetadata.GetPurpose() != cdntype.UploadPurposeRecord || implementation.mediaSize != int64(len(content)) || implementation.thumbSize != int64(len(cover)) {
		test.Fatalf("视频、封面或记录用途传输错误：%v %d %d", implementation.videoMetadata, implementation.mediaSize, implementation.thumbSize)
	}
	if result.GetMedia().GetVideoFileID() != "video-extra-id" || result.GetDuration() != 1.5 || result.GetNewMsgID() != 18446744073709551614 {
		test.Fatalf("视频上传结果字段缺失：%v", result)
	}
	item := &messagetype.RecordItem{Message: &messagetype.Message{Data: &messagetype.Message_Video{
		Video: &messagetype.Video{Media: result.GetMedia(), Thumb: result.GetThumb(), Duration: result.GetDuration()},
	}}}
	for _, message := range []*messagetype.Message{
		{Data: &messagetype.Message_Note{Note: &messagetype.Note{Items: []*messagetype.RecordItem{item}}}},
		{Data: &messagetype.Message_Record{Record: &messagetype.Record{Items: []*messagetype.RecordItem{item}}}},
	} {
		encoded, err := proto.Marshal(message)
		if err != nil {
			test.Fatal(err)
		}
		decoded := &messagetype.Message{}
		if err := proto.Unmarshal(encoded, decoded); err != nil {
			test.Fatal(err)
		}
		var video *messagetype.Video
		switch payload := decoded.GetData().(type) {
		case *messagetype.Message_Note:
			video = payload.Note.GetItems()[0].GetMessage().GetVideo()
		case *messagetype.Message_Record:
			video = payload.Record.GetItems()[0].GetMessage().GetVideo()
		}
		if video.GetMedia().GetFileID() != "video-id" || video.GetThumb().GetFileID() != "video-thumb-id" || video.GetDuration() != 1.5 {
			test.Fatalf("上传视频不能嵌入笔记或聊天记录：%v", decoded)
		}
	}
}

// TestUploadMomentsMediaStreaming 验证朋友圈上传使用独立结果并支持视频封面流
func TestUploadMomentsMediaStreaming(test *testing.T) {
	implementation := &cdnImplementation{}
	client := connectCDNService(test, func(target *grpc.Server) { Register(target, implementation) })
	image := []byte("moments-image")
	imageResult, err := client.UploadMomentsImage(context.Background(), &cdntype.MomentsImageUploadMetadata{Size: int64(len(image))}, bytes.NewReader(image))
	if err != nil {
		test.Fatal(err)
	}
	if imageResult.GetMedia().GetFileID() != "https://cdn.example/moments-image" || imageResult.GetMedia().GetAesKey() != "moments-image-key" || imageResult.GetMedia().GetMD5() != "image-md5" || imageResult.GetMedia().GetSize() != int64(len(image)) || imageResult.GetThumb().GetFileID() != "https://cdn.example/moments-thumb" || implementation.momentsImageMetadata.GetSize() != int64(len(image)) {
		test.Fatalf("朋友圈图片结果或输入元数据错误：%v %v", imageResult, implementation.momentsImageMetadata)
	}

	video := bytes.Repeat([]byte("video"), uploadChunkSize/5+1)
	thumbnail := []byte("cover")
	videoMetadata := &cdntype.MomentsVideoUploadMetadata{Size: int64(len(video)), ThumbnailSize: int64(len(thumbnail))}
	videoResult, err := client.UploadMomentsVideo(context.Background(), videoMetadata, bytes.NewReader(video), bytes.NewReader(thumbnail))
	if err != nil {
		test.Fatal(err)
	}
	if videoResult.GetMedia().GetFileID() != "https://cdn.example/moments-video" || videoResult.GetMedia().GetAesKey() != "moments-video-key" || videoResult.GetMedia().GetVideoFileID() != "moments-video-id" || videoResult.GetMedia().GetSize() != int64(len(video)) || videoResult.GetThumb().GetFileID() != "https://cdn.example/moments-video-thumb" || videoResult.GetDuration() != 12.5 || implementation.mediaSize != int64(len(video)) || implementation.thumbSize != int64(len(thumbnail)) {
		test.Fatalf("朋友圈视频结果或上传数据错误：%v %d %d", videoResult, implementation.mediaSize, implementation.thumbSize)
	}
}

// TestDownloadMediaStreaming 验证四类 CDN 下载通过 gRPC 服务端流读取
func TestDownloadMediaStreaming(test *testing.T) {
	implementation := &cdnImplementation{}
	client := connectCDNService(test, func(target *grpc.Server) { Register(target, implementation) })
	media := &messagetype.Media{FileID: "media-id", AesKey: "00112233445566778899aabbccddeeff", Size: 64}
	metadata := &cdntype.DownloadMetadata{Media: media}
	tests := []struct {
		name string // 资源类别
		open func(context.Context, *cdntype.DownloadMetadata) (io.ReadCloser, error)
	}{
		{name: "image", open: client.DownloadImage},
		{name: "video", open: client.DownloadVideo},
		{name: "video_cover", open: client.DownloadVideoCover},
		{name: "file", open: client.DownloadFile},
	}
	for _, tt := range tests {
		test.Run(tt.name, func(test *testing.T) {
			reader, err := tt.open(context.Background(), metadata)
			if err != nil {
				test.Fatal(err)
			}
			defer func() { _ = reader.Close() }()
			data, err := io.ReadAll(reader)
			if err != nil {
				test.Fatal(err)
			}
			if len(data) == 0 || implementation.downloadMethod != tt.name || implementation.downloadMetadata.GetMedia().GetFileID() != media.GetFileID() {
				test.Fatalf("下载流或请求媒体错误：method=%s bytes=%d media=%v", implementation.downloadMethod, len(data), implementation.downloadMetadata)
			}
		})
	}
}

// TestUploadDefaultsPurposeToChat 验证未指定用途时按聊天媒体上传
func TestUploadDefaultsPurposeToChat(test *testing.T) {
	implementation := &cdnImplementation{}
	client := connectCDNService(test, func(target *grpc.Server) { Register(target, implementation) })
	metadata := &cdntype.ImageUploadMetadata{Size: 3}
	if _, err := client.UploadImage(context.Background(), metadata, bytes.NewReader([]byte("img"))); err != nil {
		test.Fatal(err)
	}
	if implementation.imageMetadata.GetPurpose() != cdntype.UploadPurposeChat {
		test.Fatalf("未指定用途应按聊天用途处理：%v", implementation.imageMetadata.GetPurpose())
	}
}

// TestRecordUploadRequiresThumbnail 验证记录用途图片和视频必须返回记录封面媒体
func TestRecordUploadRequiresThumbnail(test *testing.T) {
	tests := []struct {
		name string // 媒体种类
		run  func(*Client) error
	}{
		{
			name: "图片",
			run: func(client *Client) error {
				_, err := client.UploadImage(context.Background(), &cdntype.ImageUploadMetadata{Purpose: cdntype.UploadPurposeRecord, Size: 1}, bytes.NewReader([]byte("i")))
				return err
			},
		},
		{
			name: "视频",
			run: func(client *Client) error {
				_, err := client.UploadVideo(context.Background(), &cdntype.VideoUploadMetadata{Purpose: cdntype.UploadPurposeRecord, Size: 1}, bytes.NewReader([]byte("v")), nil)
				return err
			},
		},
	}
	for _, tt := range tests {
		test.Run(tt.name, func(test *testing.T) {
			client := connectCDNService(test, func(target *grpc.Server) { Register(target, &cdnImplementation{omitThumb: true}) })
			if err := tt.run(client); status.Code(err) != codes.Internal {
				test.Fatalf("记录用途缺少缩略图时应拒绝返回：%v", err)
			}
		})
	}
}

// TestUploadRejectsSourceSizeMismatch 验证客户端拒绝与声明大小不符的文件读取器
func TestUploadRejectsSourceSizeMismatch(test *testing.T) {
	client := connectCDNService(test, func(target *grpc.Server) { Register(target, &cdnImplementation{}) })
	tests := []struct {
		name    string // 测试场景
		data    []byte // 实际数据
		wantErr string // 预期错误文本
	}{
		{name: "短于声明大小", data: []byte("x"), wantErr: "媒体数据长度小于声明大小"},
		{name: "长于声明大小", data: []byte("xxx"), wantErr: "媒体数据长度超过声明大小"},
	}
	for _, tt := range tests {
		test.Run(tt.name, func(test *testing.T) {
			metadata := &cdntype.FileUploadMetadata{Name: "file.bin", Size: 2}
			_, err := client.UploadFile(context.Background(), metadata, bytes.NewReader(tt.data))
			if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != tt.wantErr {
				test.Fatalf("文件读取器大小不匹配应返回 InvalidArgument：%v", err)
			}
		})
	}
}

// TestUploadRejectsInvalidStream 验证服务端拒绝长度不匹配和超限数据块
func TestUploadRejectsInvalidStream(test *testing.T) {
	client := connectCDNService(test, func(target *grpc.Server) { Register(target, &cdnImplementation{}) })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	sendRaw := func(size int64, chunk []byte) error {
		stream, err := client.remote.UploadFile(ctx)
		if err != nil {
			return err
		}
		if err := stream.Send(&cdnrpc.FileUploadRequest{Data: &cdnrpc.FileUploadRequest_Metadata{
			Metadata: &cdntype.FileUploadMetadata{Name: "file.bin", Size: size},
		}}); err != nil {
			return err
		}
		if err := stream.Send(&cdnrpc.FileUploadRequest{Data: &cdnrpc.FileUploadRequest_Chunk{Chunk: &cdnrpc.UploadChunk{
			Part: cdnrpc.UploadPartMedia,
			Data: chunk,
		}}}); err != nil {
			return err
		}
		_, err = stream.CloseAndRecv()
		return err
	}

	if err := sendRaw(2, []byte("x")); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("大小不匹配的文件流必须被拒绝：%v", err)
	}
	oversized := bytes.Repeat([]byte("x"), uploadChunkSize+1)
	if err := sendRaw(int64(len(oversized)), oversized); status.Code(err) != codes.InvalidArgument {
		test.Fatalf("超限数据块必须被拒绝：%v", err)
	}
}
