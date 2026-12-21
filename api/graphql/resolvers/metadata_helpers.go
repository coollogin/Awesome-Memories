package resolvers

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/99designs/gqlgen/graphql"
	"github.com/photoview/photoview/api/graphql/auth"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/metadata"
	"gorm.io/gorm"
)

func metadataActorFromContext(ctx context.Context) (*models.User, error) {
	user := auth.UserFromContext(ctx)
	if user == nil {
		return nil, auth.ErrUnauthorized
	}
	return user, nil
}

func languageTagFromPreference(pref *models.LanguageTranslation) string {
	if pref == nil {
		return ""
	}
	switch *pref {
	case models.LanguageTranslationEnglish:
		return "en"
	case models.LanguageTranslationFrench:
		return "fr"
	case models.LanguageTranslationItalian:
		return "it"
	case models.LanguageTranslationSwedish:
		return "sv"
	case models.LanguageTranslationDanish:
		return "da"
	case models.LanguageTranslationSpanish:
		return "es"
	case models.LanguageTranslationPolish:
		return "pl"
	case models.LanguageTranslationUkrainian:
		return "uk"
	case models.LanguageTranslationGerman:
		return "de"
	case models.LanguageTranslationRussian:
		return "ru"
	case models.LanguageTranslationTraditionalChineseTw:
		return "zh-TW"
	case models.LanguageTranslationTraditionalChineseHk:
		return "zh-HK"
	case models.LanguageTranslationSimplifiedChinese:
		return "zh-CN"
	case models.LanguageTranslationPortuguese:
		return "pt"
	case models.LanguageTranslationBasque:
		return "eu"
	case models.LanguageTranslationTurkish:
		return "tr"
	case models.LanguageTranslationJapanese:
		return "ja"
	case models.LanguageTranslationDutch:
		return "nl"
	default:
		return ""
	}
}

func acceptLanguageFromContext(ctx context.Context) string {
	if !graphql.HasOperationContext(ctx) {
		return ""
	}
	opCtx := graphql.GetOperationContext(ctx)
	if opCtx == nil {
		return ""
	}
	return opCtx.Headers.Get("Accept-Language")
}

func (r *mediaMetadataResolver) requestedLanguage(ctx context.Context, lang *string) (string, error) {
	if lang != nil && strings.TrimSpace(*lang) != "" {
		return *lang, nil
	}

	if user := auth.UserFromContext(ctx); user != nil {
		var prefs models.UserPreferences
		err := r.DB(ctx).Where("user_id = ?", user.ID).First(&prefs).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return "", err
		}
		if err == nil {
			if tag := languageTagFromPreference(prefs.Language); tag != "" {
				return tag, nil
			}
		}
	}

	return metadata.ParseAcceptLanguage(acceptLanguageFromContext(ctx)), nil
}

func mapWriteBackError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, metadata.ErrRevisionConflict) ||
		errors.Is(err, metadata.ErrWriteBackPlanStale) ||
		errors.Is(err, metadata.ErrWriteBackBlocked) ||
		errors.Is(err, metadata.ErrExternalOverwriteRequired) ||
		errors.Is(err, metadata.ErrWriteBackCodecUnsupported) {
		return err
	}
	switch err.Error() {
	case "unauthorized", "forbidden", "media not found":
		return err
	}
	return errors.New("metadata write-back failed")
}

func mapWriteBackPlan(plan *metadata.WriteBackPlan) *models.WriteBackPlan {
	if plan == nil {
		return nil
	}
	mapped := &models.WriteBackPlan{
		MediaID:                   plan.MediaID,
		Revision:                  plan.Revision,
		Fingerprint:               plan.Fingerprint,
		CanExecute:                plan.CanExecute,
		RequiresExternalOverwrite: plan.RequiresExternalOverwrite,
		Targets:                   make([]models.WriteBackTarget, 0, len(plan.Targets)),
		Blockers:                  make([]models.WriteBackIssue, 0, len(plan.Blockers)),
		Warnings:                  make([]models.WriteBackIssue, 0, len(plan.Warnings)),
		Diff:                      make([]models.WriteBackDiff, 0, len(plan.Diff)),
	}
	for _, target := range plan.Targets {
		mapped.Targets = append(mapped.Targets, models.WriteBackTarget{
			Kind:   target.Kind,
			Action: target.Action,
			Reason: target.Reason,
		})
	}
	for _, blocker := range plan.Blockers {
		mapped.Blockers = append(mapped.Blockers, models.WriteBackIssue{
			Code:    blocker.Code,
			Field:   blocker.Field,
			Lang:    blocker.Lang,
			Message: blocker.Message,
		})
	}
	for _, warning := range plan.Warnings {
		mapped.Warnings = append(mapped.Warnings, models.WriteBackIssue{
			Code:    warning.Code,
			Field:   warning.Field,
			Lang:    warning.Lang,
			Message: warning.Message,
		})
	}
	for _, diff := range plan.Diff {
		mapped.Diff = append(mapped.Diff, models.WriteBackDiff{
			Target:   diff.Target,
			Field:    diff.Field,
			Lang:     diff.Lang,
			Current:  diff.Current,
			Proposed: diff.Proposed,
		})
	}
	return mapped
}

func mapWriteBackResult(result *metadata.WriteBackResult) *models.WriteBackResult {
	if result == nil {
		return nil
	}
	return &models.WriteBackResult{
		LedgerID:     strconv.FormatUint(uint64(result.LedgerID), 10),
		Status:       result.Status,
		ManifestPath: result.ManifestPath,
		Metadata:     result.Metadata,
	}
}
