package system

import "gorm.io/gorm"

// readPage runs inside the caller's authorized, repeatable-read snapshot.
// A short page gives the exact count unless the offset is past the last row.
// Keep ordering, projections and limits off the count query.
func readPage(query *gorm.DB, columns, order string, page, size int, rows any, total *int64) error {
	offset := (page - 1) * size
	result := query.Session(&gorm.Session{}).Select(columns).Order(order).Offset(offset).Limit(size).Find(rows)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected < int64(size) && (offset == 0 || result.RowsAffected > 0) {
		*total = int64(offset) + result.RowsAffected
		return nil
	}
	return query.Count(total).Error
}
