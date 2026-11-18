package message

import "github.com/golemwx/sdk/types/message"

var (
	TypeAll            = messagetype.Type{Code: 0, Desc: "消息", Topic: "message", Direction: messagetype.DirectionInbound}
	TypeText           = messagetype.Type{Code: 1, Desc: "文本", Topic: "message::text", Direction: messagetype.DirectionMutual}                 // 文本消息类型
	TypeHtml           = messagetype.Type{Code: 2, Desc: "html", Topic: "message::html", Direction: messagetype.DirectionMutual}               // html消息
	TypeImage          = messagetype.Type{Code: 3, Desc: "图片", Topic: "message::image", Direction: messagetype.DirectionMutual}                // 图片消息类型
	TypeFile           = messagetype.Type{Code: 6, Desc: "文件", Topic: "message::file", Direction: messagetype.DirectionMutual}                 // 文件消息
	TypeVoice          = messagetype.Type{Code: 34, Desc: "语音", Topic: "message::voice", Direction: messagetype.DirectionMutual}               // 语音消息
	TypeVerify         = messagetype.Type{Code: 37, Desc: "好友验证", Topic: "message::verify", Direction: messagetype.DirectionMutual}            // 好友验证消息
	TypePossibleFriend = messagetype.Type{Code: 40, Desc: "可能为好友", Topic: "message::possible_friend", Direction: messagetype.DirectionInbound} // 可能为好友消息
	TypePersonalCard   = messagetype.Type{Code: 42, Desc: "个人名片", Topic: "message::personal_card", Direction: messagetype.DirectionMutual}     // 个人名片消息
	TypeVideo          = messagetype.Type{Code: 43, Desc: "视频", Topic: "message::video", Direction: messagetype.DirectionMutual}               // 视频消息
	TypeEmoji          = messagetype.Type{Code: 47, Desc: "表情包", Topic: "message::emoji", Direction: messagetype.DirectionMutual}              // 表情包消息
	TypeLocation       = messagetype.Type{Code: 48, Desc: "位置", Topic: "message::location", Direction: messagetype.DirectionMutual}            // 位置消息
	TypeAppCard        = messagetype.Type{Code: 49, Desc: "应用卡片", Topic: "message::app_card", Direction: messagetype.DirectionMutual}          // 应用消息
	TypeLink           = messagetype.Type{Code: 4905, Desc: "链接", Topic: "message::link", Direction: messagetype.DirectionMutual}              // 链接消息
	TypeFileAttach     = messagetype.Type{Code: 4906, Desc: "文件附件", Topic: "message::file::attach", Direction: messagetype.DirectionMutual}    // 文件附件消息
	TypeChatRecord     = messagetype.Type{Code: 4919, Desc: "聊天记录", Topic: "message::record", Direction: messagetype.DirectionMutual}          // 聊天记录消息
	TypeNote           = messagetype.Type{Code: 4924, Desc: "笔记", Topic: "message::note", Direction: messagetype.DirectionMutual}              // 笔记消息
	TypeMiniProgram    = messagetype.Type{Code: 4933, Desc: "小程序", Topic: "message::mini_program", Direction: messagetype.DirectionInbound}    // 小程序消息
	TypeFinder         = messagetype.Type{Code: 4951, Desc: "视频号", Topic: "message::finder", Direction: messagetype.DirectionInbound}          // 视频号消息
	TypeQuote          = messagetype.Type{Code: 4957, Desc: "引用", Topic: "message::quote", Direction: messagetype.DirectionMutual}             // 引用消息
	TypeFileNotify     = messagetype.Type{Code: 4974, Desc: "文件通知", Topic: "message::file::notify", Direction: messagetype.DirectionInbound}   // 文件通知消息
	TypeMusic          = messagetype.Type{Code: 4976, Desc: "音乐", Topic: "message::music", Direction: messagetype.DirectionMutual}             // 音乐消息
	TypeVOIP           = messagetype.Type{Code: 50, Desc: "VoIP通话", Topic: "message::voip", Direction: messagetype.DirectionInbound}           // VoIP通话消息
	TypeStatusNotify   = messagetype.Type{Code: 51, Desc: "状态通知", Topic: "message::status_notify", Direction: messagetype.DirectionInbound}    // 状态通知消息
	TypeVOIPNotify     = messagetype.Type{Code: 52, Desc: "VoIP通知", Topic: "message::voip::notify", Direction: messagetype.DirectionInbound}   // VoIP通知消息
	TypeVOIPInvite     = messagetype.Type{Code: 53, Desc: "VoIP邀请", Topic: "message::voip::invite", Direction: messagetype.DirectionInbound}   // VoIP邀请消息
	TypeTinyVideo      = messagetype.Type{Code: 62, Desc: "小视频", Topic: "message::tiny_video", Direction: messagetype.DirectionInbound}        // 小视频消息
	TypeBusinessCard   = messagetype.Type{Code: 66, Desc: "企微名片", Topic: "message::business_card", Direction: messagetype.DirectionInbound}    // 企微名片消息
	TypeSystemNotify   = messagetype.Type{Code: 9999, Desc: "系统通知", Topic: "message::system_notify", Direction: messagetype.DirectionInbound}  // 系统通知消息
	TypeSystem         = messagetype.Type{Code: 10000, Desc: "系统", Topic: "message::system", Direction: messagetype.DirectionInbound}          // 系统消息
	TypeSystemTip      = messagetype.Type{Code: 10002, Desc: "系统提示", Topic: "message::system_tip", Direction: messagetype.DirectionInbound}    // 系统提示消息
)
