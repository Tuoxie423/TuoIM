package service

import (
	"errors"

	"ginchat/config"
	"ginchat/models"
	"ginchat/utils"

	"gorm.io/gorm"
)

type GroupService struct{}

const (
	RoleOwner  = 1
	RoleAdmin  = 2
	RoleMember = 3
)

type GroupMemberInfo struct {
	UID    int64  `json:"uid"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Role   int    `json:"role"`
}

type GroupInfo struct {
	RoomID int64  `json:"room_id"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}

func (s *GroupService) CreateGroup(ownerUID int64, name string, memberUIDs []int64) (int64, error) {
	if name == "" {
		return 0, utils.NewBizError("群名称不能为空")
	}

	seen := map[int64]bool{ownerUID: true}
	uids := make([]int64, 0, len(memberUIDs))
	for _, uid := range memberUIDs {
		if !seen[uid] {
			seen[uid] = true
			uids = append(uids, uid)
		}
	}
	if len(uids) > 0 {
		var count int64
		if err := config.Global.DB.Model(&models.UserBasic{}).Where("id IN ?", uids).Count(&count).Error; err != nil {
			return 0, err
		}
		if count != int64(len(uids)) {
			return 0, utils.NewBizError("成员中有不存在的用户")
		}
	}

	var roomID int64
	err := config.Global.DB.Transaction(func(tx *gorm.DB) error {
		room := models.Room{Type: 1}
		if err := tx.Create(&room).Error; err != nil {
			return err
		}
		roomID = int64(room.ID)

		if err := tx.Create(&models.RoomGroup{RoomID: roomID, Name: name}).Error; err != nil {
			return err
		}

		members := make([]models.GroupMember, 0, len(uids)+1)
		members = append(members, models.GroupMember{GroupID: roomID, UID: ownerUID, Role: RoleOwner})
		for _, uid := range uids {
			members = append(members, models.GroupMember{GroupID: roomID, UID: uid, Role: RoleMember})
		}
		return tx.Create(&members).Error
	})
	if err != nil {
		return 0, err
	}
	return roomID, nil
}

func (s *GroupService) SendGroupMsg(fromUID, roomID int64, content string, msgType int) (*models.Message, error) {
	msg, err := newMessage(fromUID, content, msgType)
	if err != nil {
		return nil, err
	}

	if _, err := s.getMember(roomID, fromUID); err != nil {
		return nil, err
	}

	var uids []int64
	if err := config.Global.DB.Model(&models.GroupMember{}).Where("group_id = ?", roomID).
		Pluck("uid", &uids).Error; err != nil {
		return nil, err
	}

	msg.RoomID = roomID
	if err := enqueue(messageTask{Msg: msg, ToUserIDs: uids}); err != nil {
		return nil, err
	}
	return &msg, nil
}

func (s *GroupService) getMember(roomID, uid int64) (*models.GroupMember, error) {
	var member models.GroupMember
	if err := config.Global.DB.Where("group_id = ? AND uid = ?", roomID, uid).First(&member).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, utils.NewBizError("你不是该群成员")
		}
		return nil, err
	}
	return &member, nil
}

func (s *GroupService) AddMember(operatorUID, roomID, targetUID int64) error {
	op, err := s.getMember(roomID, operatorUID)
	if err != nil {
		return err
	}
	if op.Role != RoleOwner && op.Role != RoleAdmin {
		return utils.NewBizError("无权限添加成员")
	}

	var target models.UserBasic
	if err := config.Global.DB.First(&target, targetUID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return utils.NewBizError("用户不存在")
		}
		return err
	}

	err = config.Global.DB.Create(&models.GroupMember{GroupID: roomID, UID: targetUID, Role: RoleMember}).Error
	if utils.IsDuplicateKey(err) {
		return utils.NewBizError("该用户已在群里")
	}
	return err
}

func (s *GroupService) RemoveMember(operatorUID, roomID, targetUID int64) error {
	op, err := s.getMember(roomID, operatorUID)
	if err != nil {
		return err
	}

	var target models.GroupMember
	if err := config.Global.DB.Where("group_id = ? AND uid = ?", roomID, targetUID).First(&target).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return utils.NewBizError("该用户不在群里")
		}
		return err
	}

	if op.Role == RoleOwner {
		if target.Role == RoleOwner {
			return utils.NewBizError("不能移除群主")
		}
	} else if op.Role == RoleAdmin {
		if target.Role != RoleMember {
			return utils.NewBizError("管理员只能移除普通成员")
		}
	} else {
		return utils.NewBizError("无权限移除成员")
	}

	// 只标记删除会占着唯一键，导致这个人没法再进群。
	return config.Global.DB.Unscoped().Where("group_id = ? AND uid = ?", roomID, targetUID).Delete(&models.GroupMember{}).Error
}

func (s *GroupService) QuitGroup(uid, roomID int64) error {
	member, err := s.getMember(roomID, uid)
	if err != nil {
		return err
	}
	if member.Role == RoleOwner {
		return utils.NewBizError("群主不能退群")
	}
	return config.Global.DB.Unscoped().Where("group_id = ? AND uid = ?", roomID, uid).Delete(&models.GroupMember{}).Error
}

func (s *GroupService) GetGroupMemberList(uid, roomID int64) ([]GroupMemberInfo, error) {
	if _, err := s.getMember(roomID, uid); err != nil {
		return nil, err
	}

	var members []models.GroupMember
	if err := config.Global.DB.Where("group_id = ?", roomID).Find(&members).Error; err != nil {
		return nil, err
	}
	if len(members) == 0 {
		return []GroupMemberInfo{}, nil
	}

	uids := make([]int64, 0, len(members))
	for _, m := range members {
		uids = append(uids, m.UID)
	}
	var users []models.UserBasic
	config.Global.DB.Where("id IN ?", uids).Find(&users)
	userMap := make(map[int64]models.UserBasic, len(users))
	for _, u := range users {
		userMap[int64(u.ID)] = u
	}

	result := make([]GroupMemberInfo, 0, len(members))
	for _, m := range members {
		info := GroupMemberInfo{UID: m.UID, Role: m.Role}
		if u, ok := userMap[m.UID]; ok {
			info.Name = u.Name
			info.Avatar = u.Avatar
		}
		result = append(result, info)
	}
	return result, nil
}

func (s *GroupService) GetMyGroups(uid int64) ([]GroupInfo, error) {
	var members []models.GroupMember
	if err := config.Global.DB.Where("uid = ?", uid).Find(&members).Error; err != nil {
		return nil, err
	}
	if len(members) == 0 {
		return []GroupInfo{}, nil
	}

	roomIDs := make([]int64, 0, len(members))
	for _, m := range members {
		roomIDs = append(roomIDs, m.GroupID)
	}
	var groups []models.RoomGroup
	config.Global.DB.Where("room_id IN ?", roomIDs).Find(&groups)

	result := make([]GroupInfo, 0, len(groups))
	for _, g := range groups {
		result = append(result, GroupInfo{RoomID: g.RoomID, Name: g.Name, Avatar: g.Avatar})
	}
	return result, nil
}

func (s *GroupService) UpdateGroup(operatorUID, roomID int64, name, avatar string) error {
	op, err := s.getMember(roomID, operatorUID)
	if err != nil {
		return err
	}
	if op.Role != RoleOwner && op.Role != RoleAdmin {
		return utils.NewBizError("无权限修改群信息")
	}

	updates := map[string]any{}
	if name != "" {
		updates["name"] = name
	}
	if avatar != "" {
		updates["avatar"] = avatar
	}
	if len(updates) == 0 {
		return utils.NewBizError("没有要更新的字段")
	}
	return config.Global.DB.Model(&models.RoomGroup{}).Where("room_id = ?", roomID).Updates(updates).Error
}
