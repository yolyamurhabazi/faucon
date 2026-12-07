<?php

namespace App\Services\Professional;

use App\Events\LearningEvidenceRecorded;
use App\Events\SkillLevelChanged;
use App\Models\Certificate;
use App\Models\SkillEvidence;
use App\Models\UserSkill;
use App\Models\Webinar;
use App\Models\Quiz;
use App\Models\QuizzesResult;
use App\Models\WebinarAssignment;
use App\Models\WebinarAssignmentHistory;
use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Facades\DB;

class SkillProgressService
{
    private const STATUS_RANK = [
        'declared' => 10,
        'learning' => 20,
        'acquired' => 40,
        'assessed' => 60,
        'demonstrated' => 75,
        'endorsed' => 85,
        'verified' => 100,
    ];

    public function syncCourseProgress(User $user, Webinar $course, int $progress): void
    {
        $skills = $course->professionalSkills()->get();

        foreach ($skills as $skill) {
            $status = $progress >= 100 ? 'acquired' : 'learning';
            $level = $progress >= 100 ? max(1, (int) $skill->pivot->target_level) : 1;

            $this->record($user, $skill->id, $status, $level, min(100, max(0, $progress)), 'course', $course, $course->teacher_id, $progress >= 100);
        }
    }

    public function syncCertificate(Certificate $certificate): void
    {
        $course = $certificate->webinar ?: $certificate->quiz?->webinar;
        $user = $certificate->student;

        if (!$course || !$user) {
            return;
        }

        $skills = $certificate->quiz && $certificate->quiz->professionalSkills()->exists()
            ? $certificate->quiz->professionalSkills()->get()
            : $course->professionalSkills()->get();
        foreach ($skills as $skill) {
            $this->record($user, $skill->id, 'verified', max(1, (int) $skill->pivot->target_level), 100, 'certificate', $certificate, $course->teacher_id, true);
        }
    }

    public function syncQuizResult(QuizzesResult $result): void
    {
        if ($result->status !== QuizzesResult::$passed || !$result->user || !$result->quiz) {
            return;
        }
        $quiz = $result->quiz;
        $skills = $quiz->professionalSkills()->exists() ? $quiz->professionalSkills()->get() : $quiz->webinar?->professionalSkills()->get();
        $score = $quiz->total_mark > 0 ? min(100, (int) round($result->user_grade * 100 / $quiz->total_mark)) : 100;
        foreach ($skills ?: [] as $skill) {
            $this->record($result->user, $skill->id, 'assessed', max(1, (int) $skill->pivot->target_level), $score, 'quiz', $result, $quiz->creator_id, true);
        }
    }

    public function syncAssignmentResult(WebinarAssignmentHistory $history): void
    {
        if ($history->status !== WebinarAssignmentHistory::$passed || !$history->student || !$history->assignment) {
            return;
        }
        $assignment = $history->assignment;
        $skills = $assignment->professionalSkills()->exists() ? $assignment->professionalSkills()->get() : $assignment->webinar?->professionalSkills()->get();
        $score = $assignment->grade > 0 ? min(100, (int) round($history->grade * 100 / $assignment->grade)) : 100;
        foreach ($skills ?: [] as $skill) {
            $this->record($history->student, $skill->id, 'assessed', max(1, (int) $skill->pivot->target_level), $score, 'assignment', $history, $assignment->creator_id, true);
        }
    }

    public function record(User $user, int $skillId, string $status, int $level, int $progress, string $type, ?Model $source = null, ?int $issuerId = null, bool $verified = false): UserSkill
    {
        [$userSkill, $evidence, $before] = DB::transaction(function () use ($user, $skillId, $status, $level, $progress, $type, $source, $issuerId, $verified) {
            $userSkill = UserSkill::query()->firstOrNew(['user_id' => $user->id, 'skill_id' => $skillId]);
            $before = $userSkill->exists ? $userSkill->only(['status', 'level', 'progress']) : [];
            $currentRank = self::STATUS_RANK[$userSkill->status ?? 'declared'];
            $newRank = self::STATUS_RANK[$status] ?? 10;

            $userSkill->status = $newRank >= $currentRank ? $status : $userSkill->status;
            $userSkill->level = max((int) ($userSkill->level ?? 1), $level);
            $userSkill->progress = max((int) ($userSkill->progress ?? 0), $progress);
            $userSkill->is_visible ??= true;
            $userSkill->save();

            $identity = [
                'user_id' => $user->id,
                'skill_id' => $skillId,
                'evidence_type' => $type,
                'source_type' => $source ? $source->getMorphClass() : null,
                'source_id' => $source?->getKey(),
            ];

            $evidence = SkillEvidence::query()->updateOrCreate($identity, [
                'issuer_id' => $issuerId,
                'level' => $level,
                'score' => $progress,
                'verified_at' => $verified ? now() : null,
            ]);

            return [$userSkill, $evidence, $before];
        });

        LearningEvidenceRecorded::dispatch($evidence);
        if (!$before || $before !== $userSkill->only(['status', 'level', 'progress'])) {
            SkillLevelChanged::dispatch($userSkill, $before);
        }

        return $userSkill;
    }
}
