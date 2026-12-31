package data

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"roadoccupy.local/server/internal/core"
)

const complaintColumns = `c.id, c.application_id, c.app_code, c.owner_id, c.applicant_unit, c.contact, c.phone,
	c.road_text, c.occupy_date, c.start_time, c.end_time, c.reason, c.status, c.created_at,
	c.reply_operator_id, c.reply_operator, c.reply_dept, c.reply_at, c.reply_opinion`

func scanComplaint(row interface{ Scan(...any) error }) (*core.Complaint, error) {
	var complaint core.Complaint
	var occupyDate sql.NullTime
	var createdAt sql.NullTime
	var status string
	var replyOperatorID sql.NullInt64
	var replyOperator, replyDept, replyOpinion sql.NullString
	var replyAt sql.NullTime
	err := row.Scan(&complaint.ID, &complaint.ApplicationID, &complaint.AppCode, &complaint.OwnerID,
		&complaint.ApplicantUnit, &complaint.Contact, &complaint.Phone, &complaint.RoadText, &occupyDate,
		&complaint.StartTime, &complaint.EndTime, &complaint.Reason, &status, &createdAt,
		&replyOperatorID, &replyOperator, &replyDept, &replyAt, &replyOpinion)
	if err != nil {
		return nil, err
	}
	complaint.OccupyDate = dateOf(occupyDate)
	if createdAt.Valid {
		complaint.CreatedAt = createdAt.Time
	}
	complaint.Status = core.ComplaintStatus(status)
	complaint.ReplyOperatorID = int64Ptr(replyOperatorID)
	complaint.ReplyOperator = strPtr(replyOperator)
	complaint.ReplyDept = strPtr(replyDept)
	complaint.ReplyAt = stampOf(replyAt)
	complaint.ReplyOpinion = strPtr(replyOpinion)
	complaint.Photos = make([]core.ComplaintPhoto, 0)
	return &complaint, nil
}

func FindComplaintByID(ctx context.Context, ex Ex, id int64) (*core.Complaint, error) {
	row := ex.QueryRowContext(ctx, "select "+complaintColumns+" from complaint c where c.id = ? and c.project_code = ?", id, projectCode(ctx))
	complaint, err := scanComplaint(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := loadPhotos(ctx, ex, []*core.Complaint{complaint}); err != nil {
		return nil, err
	}
	return complaint, nil
}

func FindComplaintsByApplicationID(ctx context.Context, ex Ex, applicationID int64) ([]*core.Complaint, error) {
	rows, err := ex.QueryContext(ctx,
		"select "+complaintColumns+" from complaint c where c.application_id = ? and c.project_code = ? order by c.created_at desc, c.id desc",
		applicationID, projectCode(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]*core.Complaint, 0, 4)
	for rows.Next() {
		complaint, err := scanComplaint(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, complaint)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := loadPhotos(ctx, ex, list); err != nil {
		return nil, err
	}
	return list, nil
}

type ComplaintFilter struct {
	OwnerID *int64
	Status  *core.ComplaintStatus
	Page    int
	Size    int
}

func ListComplaints(ctx context.Context, ex Ex, filter ComplaintFilter) ([]*core.Complaint, int64, error) {
	clauses := make([]string, 0, 3)
	args := make([]any, 0, 4)
	clauses = append(clauses, "c.project_code = ?")
	args = append(args, projectCode(ctx))
	if filter.OwnerID != nil {
		clauses = append(clauses, "c.owner_id = ?")
		args = append(args, *filter.OwnerID)
	}
	if filter.Status != nil {
		clauses = append(clauses, "c.status = ?")
		args = append(args, string(*filter.Status))
	}
	where := " where " + strings.Join(clauses, " and ")
	var total int64
	if err := ex.QueryRowContext(ctx, "select count(*) from complaint c"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	page := filter.Page
	if page < 0 {
		page = 0
	}
	size := filter.Size
	if size < 1 {
		size = 1
	}
	if size > 100 {
		size = 100
	}
	listArgs := append(append([]any{}, args...), size, page*size)
	rows, err := ex.QueryContext(ctx,
		"select "+complaintColumns+" from complaint c"+where+" order by c.created_at desc limit ? offset ?", listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list := make([]*core.Complaint, 0, size)
	for rows.Next() {
		complaint, err := scanComplaint(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, complaint)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := loadPhotos(ctx, ex, list); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func loadPhotos(ctx context.Context, ex Ex, list []*core.Complaint) error {
	if len(list) == 0 {
		return nil
	}
	byID := make(map[int64]*core.Complaint, len(list))
	ids := make([]any, 0, len(list))
	for _, complaint := range list {
		byID[complaint.ID] = complaint
		ids = append(ids, complaint.ID)
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	rows, err := ex.QueryContext(ctx,
		`select id, complaint_id, photo_url, sort_no from complaint_photo
		 where complaint_id in (`+placeholders+`) order by complaint_id, sort_no, id`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var photo core.ComplaintPhoto
		if err := rows.Scan(&photo.ID, &photo.ComplaintID, &photo.PhotoURL, &photo.SortNo); err != nil {
			return err
		}
		if complaint, ok := byID[photo.ComplaintID]; ok {
			complaint.Photos = append(complaint.Photos, photo)
		}
	}
	return rows.Err()
}

func InsertComplaint(ctx context.Context, ex Ex, complaint *core.Complaint) (int64, error) {
	res, err := ex.ExecContext(ctx,
		`insert into complaint (project_code, application_id, app_code, owner_id, applicant_unit, contact, phone, road_text,
			occupy_date, start_time, end_time, reason, status, created_at)
		 values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		projectCode(ctx), complaint.ApplicationID, complaint.AppCode, complaint.OwnerID, complaint.ApplicantUnit, complaint.Contact,
		complaint.Phone, complaint.RoadText, string(complaint.OccupyDate), complaint.StartTime, complaint.EndTime,
		complaint.Reason, string(complaint.Status), complaint.CreatedAt)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if len(complaint.Photos) > 0 {
		var builder strings.Builder
		builder.WriteString(`insert into complaint_photo (complaint_id, photo_url, sort_no) values `)
		args := make([]any, 0, len(complaint.Photos)*3)
		for i, photo := range complaint.Photos {
			if i > 0 {
				builder.WriteString(", ")
			}
			builder.WriteString("(?, ?, ?)")
			args = append(args, id, photo.PhotoURL, photo.SortNo)
		}
		if _, err := ex.ExecContext(ctx, builder.String(), args...); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func UpdateComplaintReply(ctx context.Context, ex Ex, complaint *core.Complaint) error {
	_, err := ex.ExecContext(ctx,
		`update complaint set status = ?, reply_operator_id = ?, reply_operator = ?, reply_dept = ?,
			reply_at = ?, reply_opinion = ? where id = ? and project_code = ?`,
		string(complaint.Status), nullableID(complaint.ReplyOperatorID), nullableString(complaint.ReplyOperator),
		nullableString(complaint.ReplyDept), nullableStamp(complaint.ReplyAt),
		nullableString(complaint.ReplyOpinion), complaint.ID, projectCode(ctx))
	return err
}
