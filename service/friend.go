package service

import (
	"errors"

	"ginchat/cache"
	"ginchat/config"
	"ginchat/models"
	"ginchat/utils"

	"gorm.io/gorm"
)

type FriendService struct{}

type ApplyInfo struct {
	ApplyID int64  `json:"apply_id"`
	UID     int64  `json:"uid"`
	Name    string `json:"name"`
	Avatar  string `json:"avatar"`
	Msg     string `json:"msg"`
	Status  int    `json:"status"`
}

type FriendInfo struct {
	UID    int64  `json:"uid"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Online bool   `json:"online"`
}

type SearchUserInfo struct {
	ID     uint   `json:"ID"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	Sex    int32  `json:"sex"`
}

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

func (s *FriendService) ApplyFriend(fromUID, toUID int64, msg string) error {
	if fromUID == toUID {
		return utils.NewBizError("不能添加自己为好友")
	}

	var target models.UserBasic
	if err := config.Global.DB.First(&target, toUID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return utils.NewBizError("用户不存在")
		}
		return err
	}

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

	// 给同一个人重新发申请时，沿用上次的记录。
	var apply models.UserApply
	err := config.Global.DB.Where("uid = ? AND target_id = ?", fromUID, toUID).First(&apply).Error
	if err == nil {
		if apply.Status == 1 {
			return utils.NewBizError("已发送过申请，请等待对方同意")
		}
		return config.Global.DB.Model(&apply).Updates(map[string]any{
			"msg":         msg,
			"status":      1,
			"read_status": 1,
		}).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	apply = models.UserApply{
		UID:      fromUID,
		TargetID: toUID,
		Msg:      msg,
		Status:   1,
	}
	if err := config.Global.DB.Create(&apply).Error; err != nil {
		if utils.IsDuplicateKey(err) {
			return utils.NewBizError("已发送过申请，请等待对方同意")
		}
		return err
	}
	return nil
}

func (s *FriendService) AgreeFriend(currentUserID, applyUserID int64) error {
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
		// 只处理待审批的申请，防止重复通过。
		result := tx.Model(&models.UserApply{}).Where("id = ? AND status = ?", apply.ID, 1).Update("status", 2)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return utils.NewBizError("好友申请不存在或已处理")
		}

		// 用 map 更新，避免 GORM 忽略 false，导致删过的好友加不回来。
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
	cache.AddFriend(currentUserID, applyUserID)
	return nil
}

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

// 只从自己的好友列表里删除，对方那边还会保留。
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
	cache.RemoveFriend(uid, friendUID)
	return nil
}

func (s *FriendService) GetApplyList(uid int64) ([]ApplyInfo, error) {
	var applies []models.UserApply
	if err := config.Global.DB.Where("target_id = ?", uid).
		Order("updated_at DESC").Find(&applies).Error; err != nil {
		return nil, err
	}
	if len(applies) == 0 {
		return []ApplyInfo{}, nil
	}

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

	config.Global.DB.Model(&models.UserApply{}).
		Where("target_id = ? AND read_status = ?", uid, 1).
		Update("read_status", 2)

	return result, nil
}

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

func (s *FriendService) UnreadApplyNum(uid int64) (int64, error) {
	var count int64
	if err := config.Global.DB.Model(&models.UserApply{}).
		Where("target_id = ? AND read_status = ?", uid, 1).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}
