package service

import (
	"errors"

	"ginchat/cache"
	"ginchat/config"
	"ginchat/models"
	"ginchat/utils"

	"gorm.io/gorm"
)

// FriendService 好友业务逻辑
type FriendService struct{}

// ApplyInfo 好友申请信息（含申请人资料）
type ApplyInfo struct {
	ApplyID int64  `json:"apply_id"`
	UID     int64  `json:"uid"`
	Name    string `json:"name"`
	Avatar  string `json:"avatar"`
	Msg     string `json:"msg"`
	Status  int    `json:"status"`
}

// FriendInfo 好友信息
type FriendInfo struct {
	UID    int64  `json:"uid"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Online bool   `json:"online"` // 是否在线
}

// SearchUserInfo 搜索结果：只返回公开资料，不暴露对方 IP、设备、手机号等信息
type SearchUserInfo struct {
	ID     uint   `json:"ID"` // 字段名与 UserBasic 序列化结果一致，前端按 ID 读取
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Sex    int32  `json:"sex"`
}

// SearchUser 按手机号搜索用户
func (s *FriendService) SearchUser(phone string) (*SearchUserInfo, error) {
	var user models.UserBasic
	if err := config.Global.DB.Where("phone = ?", phone).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, utils.NewBizError("用户不存在")
		}
		return nil, err
	}
	return &SearchUserInfo{
		ID:     user.ID,
		Name:   user.Name,
		Avatar: user.Avatar,
		Sex:    user.Sex,
	}, nil
}

// ApplyFriend 发起好友申请
func (s *FriendService) ApplyFriend(fromUID, toUID int64, msg string) error {
	if fromUID == toUID {
		return utils.NewBizError("不能添加自己为好友")
	}

	// 目标用户是否存在
	var target models.UserBasic
	if err := config.Global.DB.First(&target, toUID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return utils.NewBizError("用户不存在")
		}
		return err
	}

	// 是否已经是好友（双向都未删除才算；对方单向删了我，我可以重新申请）
	var count int64
	if err := config.Global.DB.Model(&models.UserFriend{}).
		Where("(uid = ? AND friend_uid = ? AND is_deleted = ?) OR (uid = ? AND friend_uid = ? AND is_deleted = ?)",
			fromUID, toUID, false, toUID, fromUID, false).
		Count(&count).Error; err != nil {
		return err
	}
	if count == 2 {
		return utils.NewBizError("你们已经是好友了")
	}

	// (uid, target_id) 有唯一索引：以前申请过（被拒、或删好友后重加）就复用原记录，重置为待审批
	var apply models.UserApply
	err := config.Global.DB.Where("uid = ? AND target_id = ?", fromUID, toUID).First(&apply).Error
	if err == nil {
		if apply.Status == 1 {
			return utils.NewBizError("已发送过申请，请等待对方同意")
		}
		return config.Global.DB.Model(&apply).Updates(map[string]any{
			"msg":         msg,
			"status":      1, // 待审批
			"read_status": 1, // 未读
		}).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	// 首次申请
	apply = models.UserApply{
		UID:      fromUID,
		TargetID: toUID,
		Msg:      msg,
		Status:   1, // 待审批
	}
	if err := config.Global.DB.Create(&apply).Error; err != nil {
		if utils.IsDuplicateKey(err) { // 并发重复提交
			return utils.NewBizError("已发送过申请，请等待对方同意")
		}
		return err
	}
	return nil
}

// AgreeFriend 同意好友申请
func (s *FriendService) AgreeFriend(currentUserID, applyUserID int64) error {
	// 查待审批的申请（申请人 applyUserID → 接收人 currentUserID）
	var apply models.UserApply
	err := config.Global.DB.Where("uid = ? AND target_id = ? AND status = ?", applyUserID, currentUserID, 1).
		First(&apply).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return utils.NewBizError("好友申请不存在或已处理")
		}
		return err
	}

	err = config.Global.DB.Transaction(func(tx *gorm.DB) error {
		// 更新申请状态 → 已同意（带上 status = 1 条件，并发重复同意时只有一个能成功）
		result := tx.Model(&models.UserApply{}).Where("id = ? AND status = ?", apply.ID, 1).Update("status", 2)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return utils.NewBizError("好友申请不存在或已处理")
		}

		// 双向建好友关系（FirstOrCreate + Assign 处理"删过好友重新加"的复活）
		// Assign 必须用 map：用 struct 时 false 是零值会被 GORM 忽略，is_deleted 改不回来
		pairs := [][2]int64{{currentUserID, applyUserID}, {applyUserID, currentUserID}}
		for _, p := range pairs {
			if err := tx.Where("uid = ? AND friend_uid = ?", p[0], p[1]).
				Assign(map[string]any{"is_deleted": false}).
				FirstOrCreate(&models.UserFriend{UID: p[0], FriendUID: p[1]}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	cache.AddFriend(currentUserID, applyUserID) // 写好友缓存
	return nil
}

// RejectFriend 拒绝好友申请
func (s *FriendService) RejectFriend(currentUserID, applyUserID int64) error {
	result := config.Global.DB.Model(&models.UserApply{}).
		Where("uid = ? AND target_id = ? AND status = ?", applyUserID, currentUserID, 1).
		Update("status", 3)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return utils.NewBizError("好友申请不存在或已处理")
	}
	return nil
}

// DeleteFriend 删除好友（单向删除：只删自己这边）
func (s *FriendService) DeleteFriend(uid, friendUID int64) error {
	result := config.Global.DB.Model(&models.UserFriend{}).
		Where("uid = ? AND friend_uid = ? AND is_deleted = ?", uid, friendUID, false).
		Update("is_deleted", true)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return utils.NewBizError("你们还不是好友")
	}
	cache.RemoveFriend(uid, friendUID) // 清缓存
	return nil
}

// GetApplyList 查看好友申请列表（别人发给我的），并标记为已读
func (s *FriendService) GetApplyList(uid int64) ([]ApplyInfo, error) {
	var applies []models.UserApply
	if err := config.Global.DB.Where("target_id = ?", uid).
		Order("updated_at DESC").Find(&applies).Error; err != nil { // 按更新时间排：重新申请会复用旧记录
		return nil, err
	}
	if len(applies) == 0 {
		return []ApplyInfo{}, nil
	}

	// 收集申请人 uid，批量查用户信息
	uids := make([]int64, 0, len(applies))
	for _, a := range applies {
		uids = append(uids, a.UID)
	}
	var users []models.UserBasic
	config.Global.DB.Where("id IN ?", uids).Find(&users)
	userMap := make(map[int64]models.UserBasic, len(users))
	for _, u := range users {
		userMap[int64(u.ID)] = u
	}

	// 组合响应
	result := make([]ApplyInfo, 0, len(applies))
	for _, a := range applies {
		info := ApplyInfo{
			ApplyID: int64(a.ID),
			UID:     a.UID,
			Msg:     a.Msg,
			Status:  a.Status,
		}
		if u, ok := userMap[a.UID]; ok {
			info.Name = u.Name
			info.Avatar = u.Avatar
		}
		result = append(result, info)
	}

	// 标记为已读
	config.Global.DB.Model(&models.UserApply{}).
		Where("target_id = ? AND read_status = ?", uid, 1).
		Update("read_status", 2)

	return result, nil
}

// GetFriendList 好友列表
func (s *FriendService) GetFriendList(uid int64) ([]FriendInfo, error) {
	var friends []models.UserFriend
	if err := config.Global.DB.Where("uid = ? AND is_deleted = ?", uid, false).
		Find(&friends).Error; err != nil {
		return nil, err
	}
	if len(friends) == 0 {
		return []FriendInfo{}, nil
	}

	uids := make([]int64, 0, len(friends))
	for _, f := range friends {
		uids = append(uids, f.FriendUID)
	}
	var users []models.UserBasic
	config.Global.DB.Where("id IN ?", uids).Find(&users)
	userMap := make(map[int64]models.UserBasic, len(users))
	for _, u := range users {
		userMap[int64(u.ID)] = u
	}

	result := make([]FriendInfo, 0, len(friends))
	for _, f := range friends {
		info := FriendInfo{UID: f.FriendUID, Online: cache.IsOnline(f.FriendUID)}
		if u, ok := userMap[f.FriendUID]; ok {
			info.Name = u.Name
			info.Avatar = u.Avatar
		}
		result = append(result, info)
	}
	return result, nil
}

// UnreadApplyNum 未读申请数
func (s *FriendService) UnreadApplyNum(uid int64) (int64, error) {
	var count int64
	if err := config.Global.DB.Model(&models.UserApply{}).
		Where("target_id = ? AND read_status = ?", uid, 1).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}
