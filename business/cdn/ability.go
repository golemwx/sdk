// Package cdn 声明 CDN 媒体上传和下载业务能力
package cdn

import (
	"context"
	"io"

	cdntype "github.com/golemwx/sdk/types/cdn"
)

// UploadAbility 声明 CDN 媒体上传能力
type UploadAbility interface {
	// UploadFile 流式上传聊天文件或聊天记录、笔记中的文件
	// 实现必须完整读取 source 后才能返回成功
	UploadFile(ctx context.Context, metadata *cdntype.FileUploadMetadata, source io.Reader) (*cdntype.FileUploadResult, error)
	// UploadImage 流式上传聊天图片、笔记或聊天记录图片
	// 实现必须完整读取 source 后才能返回成功
	UploadImage(ctx context.Context, metadata *cdntype.ImageUploadMetadata, source io.Reader) (*cdntype.ImageUploadResult, error)
	// UploadVideo 流式上传聊天视频、笔记或聊天记录视频，可选提供自定义封面
	// 实现必须完整读取 source 及非空 thumbnail 后才能返回成功
	UploadVideo(ctx context.Context, metadata *cdntype.VideoUploadMetadata, source, thumbnail io.Reader) (*cdntype.VideoUploadResult, error)
	// UploadMomentsImage 流式上传朋友圈图片并返回发布朋友圈所需的 CDN URL
	// 实现必须完整读取 source 后才能返回成功
	UploadMomentsImage(ctx context.Context, metadata *cdntype.MomentsImageUploadMetadata, source io.Reader) (*cdntype.MomentsImageUploadResult, error)
	// UploadMomentsVideo 流式上传朋友圈视频和可选封面并返回发布朋友圈所需的 CDN 信息
	// 实现必须完整读取 source 及非空 thumbnail 后才能返回成功
	UploadMomentsVideo(ctx context.Context, metadata *cdntype.MomentsVideoUploadMetadata, source, thumbnail io.Reader) (*cdntype.MomentsVideoUploadResult, error)
}

// DownloadAbility 声明 CDN 媒体流式下载能力
type DownloadAbility interface {
	// DownloadImage 下载聊天图片正文，调用方必须关闭返回的读取器
	DownloadImage(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error)
	// DownloadVideo 下载聊天视频正文，调用方必须关闭返回的读取器
	DownloadVideo(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error)
	// DownloadVideoCover 下载聊天视频封面，调用方必须关闭返回的读取器
	DownloadVideoCover(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error)
	// DownloadFile 下载聊天文件正文，调用方必须关闭返回的读取器
	DownloadFile(ctx context.Context, metadata *cdntype.DownloadMetadata) (io.ReadCloser, error)
}

// Ability 声明完整 CDN 媒体能力
type Ability interface {
	UploadAbility
	DownloadAbility
}
