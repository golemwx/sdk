package topic

const (
	ChatroomAll                 = "chatroom"                        // 所有群事件
	ChatroomJoined              = "chatroom::joined"                // 当前账号加入群
	ChatroomLeft                = "chatroom::left"                  // 当前账号离开群
	ChatroomUpdated             = "chatroom::updated"               // 群业务资料变化
	ChatroomMemberAll           = "chatroom::member"                // 所有群成员事件
	ChatroomMemberJoined        = "chatroom::member::joined"        // 其他群成员入群
	ChatroomMemberLeft          = "chatroom::member::left"          // 其他群成员离群
	ChatroomMemberUpdated       = "chatroom::member::updated"       // 群成员业务资料变化
	ChatroomAnnouncementUpdated = "chatroom::announcement::updated" // 群公告变化
)
