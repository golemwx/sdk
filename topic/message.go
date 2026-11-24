package topic

const (
	MessageAll             = "message"                   // 所有聊天消息
	MessageText            = "message::text"             // 文本消息
	MessageHTML            = "message::html"             // HTML 消息
	MessageImage           = "message::image"            // 图片消息
	MessageFile            = "message::file"             // 文件消息及其子主题
	MessageVoice           = "message::voice"            // 语音消息
	MessageVerify          = "message::verify"           // 好友验证消息
	MessagePossibleFriend  = "message::possible_friend"  // 可能为好友消息
	MessagePersonalCard    = "message::personal_card"    // 个人名片
	MessageVideo           = "message::video"            // 视频消息
	MessageEmoji           = "message::emoji"            // 表情消息
	MessageLocation        = "message::location"         // 位置消息
	MessageAppCard         = "message::app_card"         // 应用卡片
	MessageLink            = "message::link"             // 链接消息
	MessageFileAttach      = "message::file::attach"     // 文件附件消息
	MessageRecord          = "message::record"           // 聊天记录
	MessageNote            = "message::note"             // 笔记消息
	MessageMiniProgram     = "message::mini_program"     // 小程序消息
	MessageFinder          = "message::finder"           // 视频号消息
	MessageQuote           = "message::quote"            // 文本引用消息
	MessageFileNotify      = "message::file::notify"     // 文件通知消息
	MessageMusic           = "message::music"            // 音乐消息
	MessagePat             = "message::pat"              // 拍一拍
	MessageRedPacket       = "message::red_packet"       // 红包消息
	MessageTransfer        = "message::transfer"         // 转账消息
	MessageGroupCollection = "message::group_collection" // 群收款消息
	MessageVOIP            = "message::voip"             // 通话消息及其子主题
	MessageStatusNotify    = "message::status_notify"    // 聊天状态通知
	MessageVOIPNotify      = "message::voip::notify"     // 通话通知
	MessageVOIPInvite      = "message::voip::invite"     // 通话邀请
	MessageTinyVideo       = "message::tiny_video"       // 小视频消息
	MessageBusinessCard    = "message::business_card"    // 企业微信名片
	MessageSystem          = "message::system"           // 微信系统提示及其子主题
	MessageRevoked         = "message::system::revoke"   // 消息撤回通知
)
