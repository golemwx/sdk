package cdnrpc

// protoc-gen-go-patch 展平嵌套消息名，gRPC 流代码仍使用下划线形式
type (
	FileUpload_Request          = FileUploadRequest
	FileUpload_Response         = FileUploadResponse
	ImageUpload_Request         = ImageUploadRequest
	ImageUpload_Response        = ImageUploadResponse
	VideoUpload_Request         = VideoUploadRequest
	VideoUpload_Response        = VideoUploadResponse
	MomentsImageUpload_Request  = MomentsImageUploadRequest
	MomentsImageUpload_Response = MomentsImageUploadResponse
	MomentsVideoUpload_Request  = MomentsVideoUploadRequest
	MomentsVideoUpload_Response = MomentsVideoUploadResponse
	Download_Request            = DownloadRequest
	Download_Response           = DownloadResponse
)
