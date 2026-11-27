package repository

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TriageVerdict is the latest stored tagger verdict for a thread.
type TriageVerdict struct {
	Intent  string
	Answers json.RawMessage
}

// TriageRepository reads and corrects inbox tagging verdicts by thread.
type TriageRepository struct{ db *pgxpool.Pool }

// NewTriageRepository builds the repository.
func NewTriageRepository(db *pgxpool.Pool) *TriageRepository { return &TriageRepository{db: db} }

// LatestVerdicts is each thread's most recent complete human-reply verdict.
func (r *TriageRepository) LatestVerdicts(ctx context.Context, orgID uuid.UUID, threadIDs []string) (map[string]TriageVerdict, error) {
	out := map[string]TriageVerdict{}
	if len(threadIDs) == 0 {
		return out, nil
	}
	rows, err := resultDB(ctx, r.db).Query(ctx, `
		SELECT DISTINCT ON (thread_id) thread_id, intent, answers
		FROM inbox_tag_results
		WHERE organization_id = $1 AND thread_id = ANY($2) AND status = 'complete'
		ORDER BY thread_id, created_at DESC`, orgID, threadIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var v TriageVerdict
		var answers []byte
		if err := rows.Scan(&id, &v.Intent, &answers); err != nil {
			return nil, err
		}
		v.Answers = json.RawMessage(answers)
		out[id] = v
	}
	return out, rows.Err()
}

// CorrectVerdict records a member's category on the thread's latest verdict,
// at full confidence and out of review, so drafts and stats follow it.
func (r *TriageRepository) CorrectVerdict(ctx context.Context, orgID uuid.UUID, threadID, intent string) error {
	_, err := resultDB(ctx, r.db).Exec(ctx, `
		UPDATE inbox_tag_results SET intent = $3, intent_confidence = 1, needs_review = false, review_reason = '', updated_at = now()
		WHERE id = (SELECT id FROM inbox_tag_results
		            WHERE organization_id = $1 AND thread_id = $2 AND status = 'complete'
		            ORDER BY created_at DESC LIMIT 1)`, orgID, threadID, intent)
	return err
}
