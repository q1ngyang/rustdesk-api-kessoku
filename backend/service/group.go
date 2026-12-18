package service

import (
	"github.com/q1ngyang/rustdesk-api-kessoku/v3/backend/model"
	"gorm.io/gorm"
)

type GroupService struct {
}

// InfoById 根据用户id取用户信息
func (us *GroupService) InfoById(id uint) *model.Group {
	u := &model.Group{}
	DB.Where("id = ?", id).First(u)
	return u
}

func (us *GroupService) List(page, pageSize uint, where func(tx *gorm.DB)) (res *model.GroupList) {
	res = &model.GroupList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.Group{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Scopes(Paginate(page, pageSize))
	tx.Find(&res.Groups)
	return
}

// Create 创建
func (us *GroupService) Create(u *model.Group) error {
	res := DB.Create(u).Error
	return res
}
func (us *GroupService) Delete(u *model.Group) error {
	tx := DB.Begin()
	if tx.Error != nil {
		return tx.Error
	}
	defer tx.Rollback()
	if err := AllService.AdminScopeService.RemoveResourceScopes(tx, model.AdminScopeTypeGroup, []uint{u.Id}); err != nil {
		return err
	}
	if err := tx.Delete(u).Error; err != nil {
		return err
	}
	return tx.Commit().Error
}

// Update 更新
func (us *GroupService) Update(u *model.Group) error {
	return DB.Model(u).Updates(u).Error
}

// DeviceGroupInfoById 根据用户id取用户信息
func (us *GroupService) DeviceGroupInfoById(id uint) *model.DeviceGroup {
	u := &model.DeviceGroup{}
	DB.Where("id = ?", id).First(u)
	return u
}

func (us *GroupService) DeviceGroupList(page, pageSize uint, where func(tx *gorm.DB)) (res *model.DeviceGroupList) {
	res = &model.DeviceGroupList{}
	res.Page = int64(page)
	res.PageSize = int64(pageSize)
	tx := DB.Model(&model.DeviceGroup{})
	if where != nil {
		where(tx)
	}
	tx.Count(&res.Total)
	tx.Order("id ASC").Scopes(Paginate(page, pageSize)).Find(&res.DeviceGroups)
	return
}

// DeviceGroupsForPeers resolves names from the selected peer page, including high group IDs.
func (us *GroupService) DeviceGroupsForPeers(peers []*model.Peer) ([]model.DeviceGroup, error) {
	ids := make([]uint, 0, len(peers))
	for _, peer := range peers {
		if peer.GroupId != 0 {
			ids = append(ids, peer.GroupId)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	var groups []model.DeviceGroup
	err := DB.Select("id", "name").Where("id IN ?", ids).Find(&groups).Error
	return groups, err
}

func (us *GroupService) DeviceGroupCreate(u *model.DeviceGroup) error {
	res := DB.Create(u).Error
	return res
}
func (us *GroupService) DeviceGroupDelete(u *model.DeviceGroup) error {
	return DB.Delete(u).Error
}

func (us *GroupService) DeviceGroupUpdate(u *model.DeviceGroup) error {
	return DB.Model(u).Updates(u).Error
}
