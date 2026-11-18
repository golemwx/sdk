package cdn

import (
	"context"
	"errors"
	"io"
	"sync"

	cdnability "github.com/golemwx/sdk/business/cdn"
	cdnrpc "github.com/golemwx/sdk/internal/rpc/cdn"
	cdntype "github.com/golemwx/sdk/types/cdn"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// server 将流式请求交给 frame 的 CDN 实现
type server struct {
	cdnrpc.UnimplementedServiceServer                    // 服务基础实现
	implementation                    cdnability.Ability // frame CDN 实现
}

var _ cdnrpc.ServiceServer = (*server)(nil)

// Register 注册 CDN 媒体服务
func Register(target *grpc.Server, implementation cdnability.Ability) {
	if implementation != nil {
		cdnrpc.RegisterServiceServer(target, &server{implementation: implementation})
	}
}

// UploadFile 接收文件流并调用 frame 上传实现
func (server *server) UploadFile(stream cdnrpc.Service_UploadFileServer) error {
	metadata, err := receiveMetadata(stream, (*cdnrpc.FileUploadRequest).GetMetadata)
	if err != nil {
		return err
	}
	if metadata.GetName() == "" || metadata.GetSize() < 0 {
		return status.Error(codes.InvalidArgument, "文件上传元数据无效")
	}
	reader := newUploadReader(func() (*cdnrpc.UploadChunk, error) {
		request, err := stream.Recv()
		if err != nil {
			return nil, err
		}
		return request.GetChunk(), nil
	}, cdnrpc.UploadPartMedia, metadata.GetSize())
	result, err := server.implementation.UploadFile(stream.Context(), metadata, reader)
	if err != nil {
		return err
	}
	if err := finishUpload(reader, nil); err != nil {
		return err
	}
	if result == nil || result.GetMedia() == nil {
		return status.Error(codes.Internal, "文件上传未返回媒体")
	}
	return stream.SendAndClose(&cdnrpc.FileUploadResponse{Result: result})
}

// UploadImage 接收图片流并调用 frame 上传实现
func (server *server) UploadImage(stream cdnrpc.Service_UploadImageServer) error {
	metadata, err := receiveMetadata(stream, (*cdnrpc.ImageUploadRequest).GetMetadata)
	if err != nil {
		return err
	}
	if metadata.GetSize() <= 0 {
		return status.Error(codes.InvalidArgument, "图片上传大小必须大于零")
	}
	if err := validatePurpose(metadata.GetPurpose()); err != nil {
		return err
	}
	metadata.Purpose = normalizePurpose(metadata.GetPurpose())
	reader := newUploadReader(func() (*cdnrpc.UploadChunk, error) {
		request, err := stream.Recv()
		if err != nil {
			return nil, err
		}
		return request.GetChunk(), nil
	}, cdnrpc.UploadPartMedia, metadata.GetSize())
	result, err := server.implementation.UploadImage(stream.Context(), metadata, reader)
	if err != nil {
		return err
	}
	if err := finishUpload(reader, nil); err != nil {
		return err
	}
	if result == nil || result.GetMedia() == nil {
		return status.Error(codes.Internal, "图片上传未返回正文媒体")
	}
	if metadata.GetPurpose() == cdntype.UploadPurposeRecord && result.GetThumb() == nil {
		return status.Error(codes.Internal, "记录用途图片上传未返回缩略图媒体")
	}
	return stream.SendAndClose(&cdnrpc.ImageUploadResponse{Result: result})
}

// UploadVideo 接收视频及可选封面流并调用 frame 上传实现
func (server *server) UploadVideo(stream cdnrpc.Service_UploadVideoServer) error {
	metadata, err := receiveMetadata(stream, (*cdnrpc.VideoUploadRequest).GetMetadata)
	if err != nil {
		return err
	}
	if metadata.GetSize() <= 0 || metadata.GetThumbnailSize() < 0 {
		return status.Error(codes.InvalidArgument, "视频上传大小无效")
	}
	if metadata.GetThumbnailSize() == 0 && metadata.GetThumbnailContentType() != "" {
		return status.Error(codes.InvalidArgument, "未声明封面大小时不能设置封面 MIME 类型")
	}
	if err := validatePurpose(metadata.GetPurpose()); err != nil {
		return err
	}
	metadata.Purpose = normalizePurpose(metadata.GetPurpose())
	newReader := func(part cdnrpc.UploadPart, size int64) *uploadReader {
		return newUploadReader(func() (*cdnrpc.UploadChunk, error) {
			request, err := stream.Recv()
			if err != nil {
				return nil, err
			}
			return request.GetChunk(), nil
		}, part, size)
	}
	media := newReader(cdnrpc.UploadPartMedia, metadata.GetSize())
	var thumbnail io.Reader
	var thumbnailReader *uploadReader
	if metadata.GetThumbnailSize() > 0 {
		thumbnailReader = newReader(cdnrpc.UploadPartThumbnail, metadata.GetThumbnailSize())
		thumbnail = thumbnailReader
	}
	result, err := server.implementation.UploadVideo(stream.Context(), metadata, media, thumbnail)
	if err != nil {
		return err
	}
	if err := finishUpload(media, thumbnailReader); err != nil {
		return err
	}
	if result == nil || result.GetMedia() == nil {
		return status.Error(codes.Internal, "视频上传未返回正文媒体")
	}
	if metadata.GetPurpose() == cdntype.UploadPurposeRecord && result.GetThumb() == nil {
		return status.Error(codes.Internal, "记录用途视频上传未返回封面媒体")
	}
	return stream.SendAndClose(&cdnrpc.VideoUploadResponse{Result: result})
}

// UploadMomentsImage 接收朋友圈图片流并调用 frame 上传实现
func (server *server) UploadMomentsImage(stream cdnrpc.Service_UploadMomentsImageServer) error {
	metadata, err := receiveMetadata(stream, (*cdnrpc.MomentsImageUploadRequest).GetMetadata)
	if err != nil {
		return err
	}
	if metadata.GetSize() <= 0 {
		return status.Error(codes.InvalidArgument, "朋友圈图片上传大小必须大于零")
	}
	reader := newUploadReader(func() (*cdnrpc.UploadChunk, error) {
		request, err := stream.Recv()
		if err != nil {
			return nil, err
		}
		return request.GetChunk(), nil
	}, cdnrpc.UploadPartMedia, metadata.GetSize())
	result, err := server.implementation.UploadMomentsImage(stream.Context(), metadata, reader)
	if err != nil {
		return err
	}
	if err := finishUpload(reader, nil); err != nil {
		return err
	}
	if result == nil || result.GetMedia() == nil || result.GetMedia().GetFileID() == "" {
		return status.Error(codes.Internal, "朋友圈图片上传未返回媒体 URL")
	}
	return stream.SendAndClose(&cdnrpc.MomentsImageUploadResponse{Result: result})
}

// UploadMomentsVideo 接收朋友圈视频和封面流并调用 frame 上传实现
func (server *server) UploadMomentsVideo(stream cdnrpc.Service_UploadMomentsVideoServer) error {
	metadata, err := receiveMetadata(stream, (*cdnrpc.MomentsVideoUploadRequest).GetMetadata)
	if err != nil {
		return err
	}
	if metadata.GetSize() <= 0 || metadata.GetThumbnailSize() < 0 {
		return status.Error(codes.InvalidArgument, "朋友圈视频上传大小无效")
	}
	newReader := func(part cdnrpc.UploadPart, size int64) *uploadReader {
		return newUploadReader(func() (*cdnrpc.UploadChunk, error) {
			request, err := stream.Recv()
			if err != nil {
				return nil, err
			}
			return request.GetChunk(), nil
		}, part, size)
	}
	media := newReader(cdnrpc.UploadPartMedia, metadata.GetSize())
	var thumbnail io.Reader
	var thumbnailReader *uploadReader
	if metadata.GetThumbnailSize() > 0 {
		thumbnailReader = newReader(cdnrpc.UploadPartThumbnail, metadata.GetThumbnailSize())
		thumbnail = thumbnailReader
	}
	result, err := server.implementation.UploadMomentsVideo(stream.Context(), metadata, media, thumbnail)
	if err != nil {
		return err
	}
	if err := finishUpload(media, thumbnailReader); err != nil {
		return err
	}
	if result == nil || result.GetMedia() == nil || result.GetMedia().GetFileID() == "" {
		return status.Error(codes.Internal, "朋友圈视频上传未返回媒体 URL")
	}
	return stream.SendAndClose(&cdnrpc.MomentsVideoUploadResponse{Result: result})
}

// DownloadImage 读取聊天图片并通过 gRPC 服务端流发送正文
func (server *server) DownloadImage(request *cdnrpc.DownloadRequest, stream cdnrpc.Service_DownloadImageServer) error {
	metadata, err := downloadMetadata(request)
	if err != nil {
		return err
	}
	source, err := server.implementation.DownloadImage(stream.Context(), metadata)
	if err != nil {
		return err
	}
	return sendDownload(stream, source)
}

// DownloadVideo 读取聊天视频并通过 gRPC 服务端流发送正文
func (server *server) DownloadVideo(request *cdnrpc.DownloadRequest, stream cdnrpc.Service_DownloadVideoServer) error {
	metadata, err := downloadMetadata(request)
	if err != nil {
		return err
	}
	source, err := server.implementation.DownloadVideo(stream.Context(), metadata)
	if err != nil {
		return err
	}
	return sendDownload(stream, source)
}

// DownloadVideoCover 读取聊天视频封面并通过 gRPC 服务端流发送正文
func (server *server) DownloadVideoCover(request *cdnrpc.DownloadRequest, stream cdnrpc.Service_DownloadVideoCoverServer) error {
	metadata, err := downloadMetadata(request)
	if err != nil {
		return err
	}
	source, err := server.implementation.DownloadVideoCover(stream.Context(), metadata)
	if err != nil {
		return err
	}
	return sendDownload(stream, source)
}

// DownloadFile 读取聊天文件并通过 gRPC 服务端流发送正文
func (server *server) DownloadFile(request *cdnrpc.DownloadRequest, stream cdnrpc.Service_DownloadFileServer) error {
	metadata, err := downloadMetadata(request)
	if err != nil {
		return err
	}
	source, err := server.implementation.DownloadFile(stream.Context(), metadata)
	if err != nil {
		return err
	}
	return sendDownload(stream, source)
}

// downloadMetadata 校验下载请求携带的媒体引用
func downloadMetadata(request *cdnrpc.DownloadRequest) (*cdntype.DownloadMetadata, error) {
	metadata := request.GetMetadata()
	if metadata == nil || metadata.GetMedia() == nil || metadata.GetMedia().GetFileID() == "" || metadata.GetMedia().GetAesKey() == "" || metadata.GetMedia().GetSize() < 0 {
		return nil, status.Error(codes.InvalidArgument, "CDN 下载媒体引用无效")
	}
	return metadata, nil
}

// sendDownload 将解密后的媒体读取器按小块发送并在结束时关闭
func sendDownload(stream grpc.ServerStreamingServer[cdnrpc.Download_Response], source io.ReadCloser) error {
	if source == nil {
		return status.Error(codes.Internal, "CDN 下载实现未返回数据流")
	}
	var closeOnce sync.Once
	closeSource := func() { closeOnce.Do(func() { _ = source.Close() }) }
	stop := context.AfterFunc(stream.Context(), closeSource)
	defer stop()
	defer closeSource()

	buffer := make([]byte, uploadChunkSize)
	for {
		count, readErr := source.Read(buffer)
		if count > 0 {
			if err := stream.Send(&cdnrpc.DownloadResponse{Data: append([]byte(nil), buffer[:count]...)}); err != nil {
				return err
			}
		}
		if errors.Is(readErr, io.EOF) {
			return nil
		}
		if readErr != nil {
			return readErr
		}
	}
}

// receiveMetadata 要求上传流首帧为唯一元数据帧
func receiveMetadata[Request any, Response any, Metadata any](
	stream grpc.ClientStreamingServer[Request, Response],
	getMetadata func(*Request) *Metadata,
) (*Metadata, error) {
	first, err := stream.Recv()
	if errors.Is(err, io.EOF) {
		return nil, status.Error(codes.InvalidArgument, "CDN 上传缺少元数据")
	}
	if err != nil {
		return nil, err
	}
	metadata := getMetadata(first)
	if metadata == nil {
		return nil, status.Error(codes.InvalidArgument, "CDN 上传首帧必须是元数据")
	}
	return metadata, nil
}

// newUploadReader 创建带数据段和长度校验的 gRPC reader
func newUploadReader(recv func() (*cdnrpc.UploadChunk, error), part cdnrpc.UploadPart, expected int64) *uploadReader {
	return &uploadReader{recv: recv, part: part, expected: expected}
}

// uploadReader 按需读取 gRPC 数据帧并校验声明长度
type uploadReader struct {
	recv     func() (*cdnrpc.UploadChunk, error) // 接收下一个上传数据块
	part     cdnrpc.UploadPart                   // 预期的数据段
	expected int64                               // 声明的总字节数
	received int64                               // 已接收的字节数
	chunk    []byte                              // 尚未读取的数据块
	complete bool                                // 是否已读完声明的数据段
	readErr  error                               // 数据流终止错误
}

// Read 按需读取数据帧并校验流的顺序与总长度
func (reader *uploadReader) Read(target []byte) (int, error) {
	if len(target) == 0 {
		return 0, nil
	}
	for len(reader.chunk) == 0 {
		if reader.readErr != nil {
			return 0, reader.readErr
		}
		if reader.complete {
			return 0, io.EOF
		}
		if reader.received == reader.expected {
			reader.complete = true
			return 0, io.EOF
		}

		chunk, err := reader.recv()
		if errors.Is(err, io.EOF) {
			if reader.received != reader.expected {
				reader.readErr = status.Error(codes.InvalidArgument, "媒体数据长度小于声明大小")
				return 0, reader.readErr
			}
			reader.complete = true
			return 0, io.EOF
		}
		if err != nil {
			reader.readErr = err
			return 0, err
		}
		if chunk == nil || chunk.GetPart() != reader.part || len(chunk.GetData()) == 0 {
			reader.readErr = status.Error(codes.InvalidArgument, "CDN 上传数据段或数据块无效")
			return 0, reader.readErr
		}
		if len(chunk.GetData()) > uploadChunkSize {
			reader.readErr = status.Error(codes.InvalidArgument, "媒体数据块超过大小限制")
			return 0, reader.readErr
		}
		if int64(len(chunk.GetData())) > reader.expected-reader.received {
			reader.readErr = status.Error(codes.InvalidArgument, "媒体数据长度超过声明大小")
			return 0, reader.readErr
		}
		reader.received += int64(len(chunk.GetData()))
		reader.chunk = chunk.GetData()
	}

	count := copy(target, reader.chunk)
	reader.chunk = reader.chunk[count:]
	return count, nil
}

// finishUpload 确认实现已消费所有数据且流中没有额外数据
func finishUpload(media, thumbnail *uploadReader) error {
	if media == nil || !media.complete || thumbnail != nil && !thumbnail.complete {
		return status.Error(codes.FailedPrecondition, "CDN 上传实现必须读取完整数据流")
	}
	if thumbnail != nil {
		return thumbnail.verifyEOF()
	}
	return media.verifyEOF()
}

// verifyEOF 确认已声明的数据段后没有多余帧
func (reader *uploadReader) verifyEOF() error {
	chunk, err := reader.recv()
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	if chunk == nil {
		return status.Error(codes.InvalidArgument, "CDN 上传包含未声明的数据帧")
	}
	if chunk.GetPart() == reader.part {
		return status.Error(codes.InvalidArgument, "媒体数据长度超过声明大小")
	}
	return status.Error(codes.InvalidArgument, "CDN 上传包含未声明的数据段")
}

// normalizePurpose 将未指定的用途映射为普通聊天图片或视频
func normalizePurpose(purpose cdntype.UploadPurpose) cdntype.UploadPurpose {
	if purpose == cdntype.UploadPurposeUnspecified {
		return cdntype.UploadPurposeChat
	}
	return purpose
}
