package service

import (
	"errors"
	"regexp"

	"ginchat/config"
	"ginchat/models"
	"ginchat/utils"

	"gorm.io/gorm"
)

type UserService struct{}

var phoneRegexp = regexp.MustCompile(`^1[3-9]\d{9}$`)

const (
	UserStatusDisabled = 2
)

func (s *UserService) Register(name, password, phone string) (*models.UserBasic, error) {
	if name == "" || password == "" {
		return nil, utils.NewBizError("用户名和密码不能为空")
	}
	if len(password) < 6 {
		return nil, utils.NewBizError("密码长度不能少于6位")
	}
	if !phoneRegexp.MatchString(phone) {
		return nil, utils.NewBizError("手机号格式不正确")
	}

	var count int64
	if err := config.Global.DB.Model(&models.UserBasic{}).Where("phone = ?", phone).Count(&count).Error; err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, utils.NewBizError("该手机号已注册")
	}

	hash, err := utils.HashPassword(password)
	if err != nil {
		return nil, err
	}
	user := models.UserBasic{
		Name:     name,
		PassWord: hash,
		Phone:    phone,
	}
	if err := config.Global.DB.Create(&user).Error; err != nil {
		if utils.IsDuplicateKey(err) {
			return nil, utils.NewBizError("该手机号已注册")
		}
		return nil, err
	}
	return &user, nil
}

// 账号不存在和密码错误用同一句提示，免得别人试出哪些号码注册过。
func (s *UserService) Login(phone, password string) (*models.UserBasic, error) {
	var user models.UserBasic
	if err := config.Global.DB.Where("phone = ?", phone).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, utils.NewBizError("用户名或密码错误")
		}
		return nil, err
	}
	if !utils.CheckPasswordHash(password, user.PassWord) {
		return nil, utils.NewBizError("用户名或密码错误")
	}
	if user.Status == UserStatusDisabled {
		return nil, utils.NewBizError("账号已被禁用")
	}
	return &user, nil
}

func (s *UserService) GetUserByID(id int64) (*models.UserBasic, error) {
	var user models.UserBasic
	if err := config.Global.DB.First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, utils.NewBizError("用户不存在")
		}
		return nil, err
	}
	return &user, nil
}

func (s *UserService) UpdateUser(id int64, name, avatar string, sex int32) error {
	updates := map[string]any{}
	if name != "" {
		updates["name"] = name
	}
	if avatar != "" {
		updates["avatar"] = avatar
	}
	if sex != 0 {
		if sex < 1 || sex > 3 {
			return utils.NewBizError("性别取值只能是 1男 2女 3未知")
		}
		updates["sex"] = sex
	}
	if len(updates) == 0 {
		return utils.NewBizError("没有要更新的字段")
	}
	return config.Global.DB.Model(&models.UserBasic{}).Where("id = ?", id).Updates(updates).Error
}
