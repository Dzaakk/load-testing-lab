package service

import (
	"context"
	"time"

	"load-testing-lab/internal/model"
)

type salesSummarizer interface {
	SalesSummary(context.Context, *time.Time, *time.Time) (model.SalesSummary, error)
}

type ReportService struct {
	reports salesSummarizer
}

func NewReportService(reports salesSummarizer) *ReportService {
	return &ReportService{reports: reports}
}

func (s *ReportService) SalesSummary(ctx context.Context, from, to *time.Time) (model.SalesSummary, error) {
	if from != nil && to != nil && !from.Before(*to) {
		return model.SalesSummary{}, ErrInvalidDateRange
	}
	return s.reports.SalesSummary(ctx, from, to)
}
