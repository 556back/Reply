package repositories

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ForOrganization scopes queries on models that own an organization_id column.
func ForOrganization(db *gorm.DB, organizationID int64) *gorm.DB {
	return db.Where(clause.Eq{
		Column: clause.Column{Table: clause.CurrentTable, Name: "organization_id"},
		Value:  organizationID,
	}).Session(&gorm.Session{})
}

// ForOrganizationChild derives scope from a record's owning parent.
// foreignKey is a column name chosen by the caller in code.
func ForOrganizationChild(db *gorm.DB, organizationID int64, parent any, foreignKey string) *gorm.DB {
	parents := ForOrganization(db.Session(&gorm.Session{NewDB: true}), organizationID).Model(parent).Select("id")
	return db.Where(foreignKey+" IN (?)", parents).Session(&gorm.Session{})
}

func UpdateOrganizationRecord(db *gorm.DB, organizationID, id int64, value any) error {
	if id <= 0 {
		return gorm.ErrMissingWhereClause
	}
	return ForOrganization(db, organizationID).Model(value).Where("id = ?", id).Select("*").Omit("id").Updates(value).Error
}
