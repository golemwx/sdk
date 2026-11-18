// Package cdn 包装 CDN 媒体上传和下载业务 RPC
package cdn

import (
	"context"
	"errors"
	"io"

	cdnability "github.com/golemwx/sdk/business/cdn"
	"github.com/golemwx/sdk/internal/fault"
	cdnrpc "github.com/golemwx/sdk/internal/rpc/cdn"
	cdntype "github.com/golemwx/sdk/types/cdn"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// uploadChunkSize 限制单个 gRPC 数据帧的大小
const uploadChunkSize = 64 << 10

// Client 实现公开 CDN 媒体能力
type Client struct {
	remote cdnrpc.ServiceClient // 生成的传输客户端
}

var _ cdnability.Ability = (*Client)(nil)

// NewClient 构造连接上的 CDN 媒体能力
func NewClient(connection grpc.ClientConnInterface) *Client {
	return &Client{remote: cdnrpc.NewServiceClient(connection)}
}

// UploadFile 分块上传文件并返回可用于消息或记录条目的媒体
func (client *Client) UploadFile(ctx context.Context, metadata *cdntype.FileUploadMetadata, source io.Reader) (*cdntype.FileUploadResult, error) {
	if err := fault.Context(ctx, "cdn.upload_file"); err != nil {
		return nil, err
	}
	if metadata == nil || metadata.GetName() == "" || metadata.GetSize() < 0 || source == nil {
		return nil, status.Error(codes.InvalidArgument, "文件元数据或数据流无效")
	}

	uploadCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := client.remote.UploadFile(uploadCtx)
	if err != nil {
		return nil, err
	}
	if err := stream.Send(&cdnrpc.FileUploadRequest{Data: &cdnrpc.FileUploadRequest_Metadata{Metadata: metadata}}); err != nil {
		return nil, err
	}
	if err := sendReader(source, metadata.GetSize(), func(data []byte) error {
		return stream.Send(&cdnrpc.FileUploadRequest{Data: &cdnrpc.FileUploadRequest_Chunk{Chunk: &cdnrpc.UploadChunk{
			Part: cdnrpc.UploadPartMedia,
			Data: data,
		}}})
	}); err != nil {
		return nil, err
	}

	response, err := stream.CloseAndRecv()
	if err != nil {
		return nil, err
	}
	if response.GetResult() == nil || response.GetResult().GetMedia() == nil {
		return nil, status.Error(codes.Internal, "文件上传未返回媒体")
	}
	return response.GetResult(), nil
}

// UploadImage 分块上传图片并返回正文、缩略图和记录所需的媒体信息
func (client *Client) UploadImage(ctx context.Context, metadata *cdntype.ImageUploadMetadata, source io.Reader) (*cdntype.ImageUploadResult, error) {
	if err := fault.Context(ctx, "cdn.upload_image"); err != nil {
		return nil, err
	}
	if metadata == nil {
		return nil, status.Error(codes.InvalidArgument, "图片上传元数据不能为空")
	}
	if err := validatePurpose(metadata.GetPurpose()); err != nil {
		return nil, err
	}
	if metadata.GetSize() <= 0 || source == nil {
		return nil, status.Error(codes.InvalidArgument, "图片元数据或数据流无效")
	}

	uploadCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := client.remote.UploadImage(uploadCtx)
	if err != nil {
		return nil, err
	}
	if err := stream.Send(&cdnrpc.ImageUploadRequest{Data: &cdnrpc.ImageUploadRequest_Metadata{Metadata: metadata}}); err != nil {
		return nil, err
	}
	if err := sendReader(source, metadata.GetSize(), func(data []byte) error {
		return stream.Send(&cdnrpc.ImageUploadRequest{Data: &cdnrpc.ImageUploadRequest_Chunk{Chunk: &cdnrpc.UploadChunk{
			Part: cdnrpc.UploadPartMedia,
			Data: data,
		}}})
	}); err != nil {
		return nil, err
	}

	response, err := stream.CloseAndRecv()
	if err != nil {
		return nil, err
	}
	if response.GetResult() == nil || response.GetResult().GetMedia() == nil {
		return nil, status.Error(codes.Internal, "图片上传未返回正文媒体")
	}
	return response.GetResult(), nil
}

// UploadVideo 分块上传视频及可选封面并返回视频元数据
func (client *Client) UploadVideo(ctx context.Context, metadata *cdntype.VideoUploadMetadata, source, thumbnail io.Reader) (*cdntype.VideoUploadResult, error) {
	if err := fault.Context(ctx, "cdn.upload_video"); err != nil {
		return nil, err
	}
	if metadata == nil {
		return nil, status.Error(codes.InvalidArgument, "视频上传元数据不能为空")
	}
	if err := validatePurpose(metadata.GetPurpose()); err != nil {
		return nil, err
	}
	if metadata.GetSize() <= 0 || metadata.GetThumbnailSize() < 0 || source == nil {
		return nil, status.Error(codes.InvalidArgument, "视频元数据或数据流无效")
	}
	if metadata.GetThumbnailSize() > 0 && thumbnail == nil {
		return nil, status.Error(codes.InvalidArgument, "声明了封面大小但未提供封面数据流")
	}
	if metadata.GetThumbnailSize() == 0 && thumbnail != nil {
		return nil, status.Error(codes.InvalidArgument, "提供了封面数据流但未声明封面大小")
	}
	if metadata.GetThumbnailSize() == 0 && metadata.GetThumbnailContentType() != "" {
		return nil, status.Error(codes.InvalidArgument, "未声明封面大小时不能设置封面 MIME 类型")
	}

	uploadCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := client.remote.UploadVideo(uploadCtx)
	if err != nil {
		return nil, err
	}
	if err := stream.Send(&cdnrpc.VideoUploadRequest{Data: &cdnrpc.VideoUploadRequest_Metadata{Metadata: metadata}}); err != nil {
		return nil, err
	}
	if err := sendReader(source, metadata.GetSize(), func(data []byte) error {
		return stream.Send(&cdnrpc.VideoUploadRequest{Data: &cdnrpc.VideoUploadRequest_Chunk{Chunk: &cdnrpc.UploadChunk{
			Part: cdnrpc.UploadPartMedia,
			Data: data,
		}}})
	}); err != nil {
		return nil, err
	}
	if thumbnail != nil {
		if err := sendReader(thumbnail, metadata.GetThumbnailSize(), func(data []byte) error {
			return stream.Send(&cdnrpc.VideoUploadRequest{Data: &cdnrpc.VideoUploadRequest_Chunk{Chunk: &cdnrpc.UploadChunk{
				Part: cdnrpc.UploadPartThumbnail,
				Data: data,
			}}})
		}); err != nil {
			return nil, err
		}
	}

	response, err := stream.CloseAndRecv()
	if err != nil {
		return nil, err
	}
	if response.GetResult() == nil || response.GetResult().GetMedia() == nil {
		return nil, status.Error(codes.Internal, "视频上传未返回正文媒体")
	}
	return response.GetResult(), nil
}

// UploadMomentsImage 分块上传朋友圈图片并返回朋友圈发布所需的 CDN 信息
func (client *Client) UploadMomentsImage(ctx context.Context, metadata *cdntype.MomentsImageUploadMetadata, source io.Reader) (*cdntype.MomentsImageUploadResult, error) {
	if err := fault.Context(ctx, "cdn.upload_moments_image"); err != nil {
		return nil, err
	}
	if metadata == nil || metadata.GetSize() <= 0 || source == nil {
		return nil, status.Error(codes.InvalidArgument, "朋友圈图片元数据或数据流无效")
	}

	uploadCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := client.remote.UploadMomentsImage(uploadCtx)
	if err != nil {
		return nil, err
	}
	if err := stream.Send(&cdnrpc.MomentsImageUploadRequest{Data: &cdnrpc.MomentsImageUploadRequest_Metadata{Metadata: metadata}}); err != nil {
		return nil, err
	}
	if err := sendReader(source, metadata.GetSize(), func(data []byte) error {
		return stream.Send(&cdnrpc.MomentsImageUploadRequest{Data: &cdnrpc.MomentsImageUploadRequest_Chunk{Chunk: &cdnrpc.UploadChunk{
			Part: cdnrpc.UploadPartMedia,
			Data: data,
		}}})
	}); err != nil {
		return nil, err
	}

	response, err := stream.CloseAndRecv()
	if err != nil {
		return nil, err
	}
	if response.GetResult() == nil || response.GetResult().GetMedia() == nil || response.GetResult().GetMedia().GetFileID() == "" {
		return nil, status.Error(codes.Internal, "朋友圈图片上传未返回媒体 URL")
	}
	return response.GetResult(), nil
}

// UploadMomentsVideo 分块上传朋友圈视频及可选封面
func (client *Client) UploadMomentsVideo(ctx context.Context, metadata *cdntype.MomentsVideoUploadMetadata, source, thumbnail io.Reader) (*cdntype.MomentsVideoUploadResult, error) {
	if err := fault.Context(ctx, "cdn.upload_moments_video"); err != nil {
		return nil, err
	}
	if metadata == nil || metadata.GetSize() <= 0 || metadata.GetThumbnailSize() < 0 || source == nil {
		return nil, status.Error(codes.InvalidArgument, "朋友圈视频元数据或数据流无效")
	}
	if metadata.GetThumbnailSize() > 0 && thumbnail == nil {
		return nil, status.Error(codes.InvalidArgument, "声明了朋友圈封面大小但未提供封面数据流")
	}
	if metadata.GetThumbnailSize() == 0 && thumbnail != nil {
		return nil, status.Error(codes.InvalidArgument, "提供了朋友圈封面数据流但未声明封面大小")
	}

	uploadCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := client.remote.UploadMomentsVideo(uploadCtx)
	if err != nil {
		return nil, err
	}
	if err := stream.Send(&cdnrpc.MomentsVideoUploadRequest{Data: &cdnrpc.MomentsVideoUploadRequest_Metadata{Metadata: metadata}}); err != nil {
		return nil, err
	}
	if err := sendReader(source, metadata.GetSize(), func(data []byte) error {
		return stream.Send(&cdnrpc.MomentsVideoUploadRequest{Data: &cdnrpc.MomentsVideoUploadRequest_Chunk{Chunk: &cdnrpc.UploadChunk{
			Part: cdnrpc.UploadPartMedia,
			Data: data,
		}}})
	}); err != nil {
		return nil, err
	}
	if thumbnail != nil {
		if err := sendReader(thumbnail, metadata.GetThumbnailSize(), func(data []byte) error {
			return stream.Send(&cdnrpc.MomentsVideoUploadRequest{Data: &cdnrpc.MomentsVideoUploadRequest_Chunk{Chunk: &cdnrpc.UploadChunk{
				Part: cdnrpc.UploadPartThumbnail,
				Data: data,
			}}})
		}); err != nil {
			return nil, err
		}
	}

	response, err := stream.CloseAndRecv()
	if err != nil {
		return nil, err
	}
	if response.GetResult() == nil || response.GetResult().GetMedia() == nil || response.GetResult().GetMedia().GetFileID() == "" {
		return nil, status.Error(codes.Internal, "朋友圈视频上传未返回媒体 URL")
	}
	return response.GetResult(), nil
}

// DownloadImage 下载图片并返回可分块读取的正文
func (client *Client) DownloadImage(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	return client.download(ctx, "cdn.download_image", metadata, client.remote.DownloadImage)
}

// DownloadVideo 下载视频并返回可分块读取的正文
func (client *Client) DownloadVideo(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	return client.download(ctx, "cdn.download_video", metadata, client.remote.DownloadVideo)
}

// DownloadVideoCover 下载视频封面并返回可分块读取的正文
func (client *Client) DownloadVideoCover(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	return client.download(ctx, "cdn.download_video_cover", metadata, client.remote.DownloadVideoCover)
}

// DownloadFile 下载文件并返回可分块读取的正文
func (client *Client) DownloadFile(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error) {
	return client.download(ctx, "cdn.download_file", metadata, client.remote.DownloadFile)
}

type openDownloadStream func(context.Context, *cdnrpc.DownloadRequest, ...grpc.CallOption) (grpc.ServerStreamingClient[cdnrpc.Download_Response], error)

// download 校验媒体引用并建立服务端流，读取器关闭时取消底层 RPC
func (client *Client) download(ctx context.Context, operation string, metadata *cdntype.DownloadMetadata, open openDownloadStream) (io.ReadCloser, error) {
	if err := fault.Context(ctx, operation); err != nil {
		return nil, err
	}
	if metadata == nil || metadata.GetMedia() == nil || metadata.GetMedia().GetFileID() == "" || metadata.GetMedia().GetAesKey() == "" || metadata.GetMedia().GetSize() < 0 {
		return nil, status.Error(codes.InvalidArgument, "CDN 下载媒体引用无效")
	}

	downloadCtx, cancel := context.WithCancel(ctx)
	stream, err := open(downloadCtx, &cdnrpc.DownloadRequest{Metadata: metadata})
	if err != nil {
		cancel()
		return nil, err
	}
	return &downloadReader{stream: stream, cancel: cancel}, nil
}

// downloadReader 将 gRPC 服务端流包装为可关闭的读取器
type downloadReader struct {
	stream grpc.ServerStreamingClient[cdnrpc.Download_Response] // CDN 下载数据流
	cancel context.CancelFunc                                   // 取消底层 RPC
	chunk  []byte                                               // 尚未读取的数据块
	err    error                                                // 数据流终止错误
	closed bool                                                 // 读取器是否已关闭
}

// Read 从 CDN 下载流读取下一段解密后的媒体正文
func (reader *downloadReader) Read(target []byte) (int, error) {
	if len(target) == 0 {
		return 0, nil
	}
	if reader.closed {
		return 0, io.ErrClosedPipe
	}
	for len(reader.chunk) == 0 {
		if reader.err != nil {
			return 0, reader.err
		}
		response, err := reader.stream.Recv()
		if err != nil {
			reader.err = err
			reader.cancel()
			return 0, err
		}
		reader.chunk = response.GetData()
	}

	count := copy(target, reader.chunk)
	reader.chunk = reader.chunk[count:]
	return count, nil
}

// Close 取消 CDN 下载流并释放 gRPC 资源
func (reader *downloadReader) Close() error {
	if !reader.closed {
		reader.closed = true
		reader.cancel()
	}
	return nil
}

// sendReader 按声明长度分块发送一个媒体数据段
func sendReader(source io.Reader, expected int64, send func([]byte) error) error {
	buffer := make([]byte, uploadChunkSize)
	var sent int64
	for sent < expected {
		limit := min(int64(len(buffer)), expected-sent)
		count, readErr := io.ReadFull(source, buffer[:limit])
		if count > 0 {
			if err := send(append([]byte(nil), buffer[:count]...)); err != nil {
				return err
			}
			sent += int64(count)
		}
		if errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF) {
			return status.Error(codes.InvalidArgument, "媒体数据长度小于声明大小")
		}
		if readErr != nil {
			return readErr
		}
	}

	var extra [1]byte
	count, err := source.Read(extra[:])
	if count > 0 {
		return status.Error(codes.InvalidArgument, "媒体数据长度超过声明大小")
	}
	if !errors.Is(err, io.EOF) {
		if err != nil {
			return err
		}
		return status.Error(codes.InvalidArgument, "媒体数据流未在声明大小处结束")
	}
	return nil
}

// validatePurpose 检查图片或视频的 CDN 用途
func validatePurpose(purpose cdntype.UploadPurpose) error {
	switch purpose {
	case cdntype.UploadPurposeUnspecified, cdntype.UploadPurposeChat, cdntype.UploadPurposeRecord:
		return nil
	default:
		return status.Error(codes.InvalidArgument, "不支持的媒体用途")
	}
}
