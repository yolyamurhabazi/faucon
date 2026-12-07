<?php

namespace App\Services\Email;

use App\Models\EmailPreference;
use App\Models\Job;
use App\Models\Notification;
use App\Models\ProfessionalProject;
use App\Models\PublicationEmailDelivery;
use App\Models\ResearchRecord;
use App\Models\Startup;
use App\User;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Facades\URL;
use Illuminate\Support\Str;

class PublicationAnnouncementService
{
    public function __construct(
        private PublicationEmailAudienceService $audience,
        private TransactionalEmailService $email
    ) {
    }

    public function announce(Model $content): int
    {
        if (!config('mail.discovery_enabled') || !$this->isPubliclyPublished($content)) {
            return 0;
        }

        $category = $this->preferenceCategory($content);
        if (!$category) {
            return 0;
        }

        $sent = 0;
        foreach ($this->audience->for($content) as $user) {
            if (!EmailPreference::allows($user, $category)) {
                $this->recordSkipped($content, $user, 'preference_disabled');
                continue;
            }

            $delivery = $this->delivery($content, $user);
            if ($delivery->status === 'sent' || ($delivery->status === 'failed' && $delivery->attempts >= 3)) {
                continue;
            }

            $previousLocale = app()->getLocale();
            app()->setLocale(mb_strtolower($user->language ?: getDefaultLocale()));
            try {
                $payload = $this->payload($content, $user, $category);
                $delivered = $this->email->sendToUser($user, $payload);
                $delivery->update([
                    'status' => $delivered ? 'sent' : 'failed',
                    'attempts' => $delivery->attempts + 1,
                    'failure_code' => $delivered ? null : 'mailer_rejected',
                    'sent_at' => $delivered ? now() : null,
                ]);

                if ($delivered) {
                    Notification::query()->firstOrCreate([
                        'user_id' => $user->id,
                        'title' => $payload['title'],
                        'message' => $payload['message'],
                        'sender' => Notification::$SystemSender,
                        'type' => 'single',
                    ], ['created_at' => time()]);
                    $sent++;
                }
            } finally {
                app()->setLocale($previousLocale);
            }
        }

        return $sent;
    }

    private function payload(Model $content, User $user, string $preferenceCategory): array
    {
        $base = [
            'recipient_name' => $user->full_name,
            'unsubscribe_url' => URL::signedRoute('email-preferences.unsubscribe', [
                'userId' => $user->id,
                'category' => $preferenceCategory,
            ]),
        ];

        if ($content instanceof Job) {
            return $base + [
                'title' => trans('transactional_email.new_job_title'),
                'message' => trans('transactional_email.new_job_message'),
                'category' => 'career',
                'content_badge' => trans('transactional_email.new_job_badge'),
                'content_icon' => '💼',
                'content_title' => $content->title,
                'content_summary' => $content->summary ?: $content->seo_description,
                'content_image' => ['source' => $content->cover_image ?: $content->thumbnail, 'alt' => $content->title],
                'content_meta' => array_filter([
                    trans('transactional_email.meta_company') => $content->creator?->full_name,
                    trans('transactional_email.meta_work_arrangement') => $this->label($content->work_arrangement),
                    trans('transactional_email.meta_employment_type') => $content->employmentType?->title,
                    trans('transactional_email.meta_salary') => $this->jobSalary($content),
                    trans('transactional_email.meta_skills') => $this->skills($content->professionalSkills),
                ]),
                'action_url' => $content->getUrl(),
            ];
        }

        if ($content instanceof ProfessionalProject) {
            $content->loadMissing(['owner', 'skills.translations', 'media']);
            $image = $content->cover_image ?: optional($content->media->firstWhere('type', 'image'))->url;
            return $base + [
                'title' => trans('transactional_email.new_project_title'),
                'message' => trans('transactional_email.new_project_message'),
                'category' => 'project',
                'content_badge' => trans('transactional_email.new_project_badge'),
                'content_icon' => '◆',
                'content_title' => $content->title,
                'content_summary' => $content->summary ?: $content->description,
                'content_image' => ['source' => $image, 'alt' => $content->title],
                'content_meta' => array_filter([
                    trans('transactional_email.meta_owner') => $content->owner?->full_name,
                    trans('transactional_email.meta_skills') => $this->skills($content->skills),
                    trans('transactional_email.meta_collaborators') => $content->looking_for_collaborators ? trans('transactional_email.collaborators_open') : null,
                ]),
                'action_url' => url('/projects/' . $content->slug),
            ];
        }

        if ($content instanceof Startup) {
            $content->loadMissing('owner');
            return $base + [
                'title' => trans('transactional_email.new_startup_title'),
                'message' => trans('transactional_email.new_startup_message'),
                'category' => 'startup',
                'content_badge' => trans('transactional_email.new_startup_badge'),
                'content_icon' => '▲',
                'content_title' => $content->name,
                'content_summary' => $content->tagline ?: $content->pitch,
                'content_image' => ['source' => $content->cover_image ?: $content->logo, 'alt' => $content->name],
                'content_meta' => array_filter([
                    trans('transactional_email.meta_owner') => $content->owner?->full_name,
                    trans('transactional_email.meta_sector') => $content->sector,
                    trans('transactional_email.meta_stage') => $this->label($content->stage),
                    trans('transactional_email.meta_country') => $content->country,
                ]),
                'action_url' => url('/startups/' . $content->slug),
            ];
        }

        /** @var ResearchRecord $content */
        $content->loadMissing(['owner', 'contributors', 'subjects.translations']);
        return $base + [
            'title' => trans('transactional_email.new_research_title'),
            'message' => trans('transactional_email.new_research_message'),
            'category' => 'research',
            'content_badge' => trans('transactional_email.new_research_badge'),
            'content_icon' => 'R',
            'content_title' => $content->title,
            'content_summary' => $content->abstract ?: $content->description,
            'content_image' => ['source' => $content->cover_image, 'alt' => $content->title],
            'content_meta' => array_filter([
                trans('transactional_email.meta_author') => $content->contributors->pluck('display_name')->take(3)->implode(', ') ?: $content->owner?->full_name,
                trans('transactional_email.meta_type') => $this->label($content->type),
                trans('transactional_email.meta_language') => strtoupper((string) $content->language),
                trans('transactional_email.meta_publication_date') => optional($content->publication_date ?: $content->published_at)->format('d/m/Y'),
            ]),
            'action_url' => $content->canonical_url,
        ];
    }

    private function delivery(Model $content, User $user): PublicationEmailDelivery
    {
        return PublicationEmailDelivery::query()->firstOrCreate([
            'recipient_hash' => hash('sha256', mb_strtolower(trim($user->email))),
            'publishable_type' => $content->getMorphClass(),
            'publishable_id' => $content->getKey(),
            'event_key' => 'published',
        ], [
            'user_id' => $user->id,
            'status' => 'pending',
        ]);
    }

    private function recordSkipped(Model $content, User $user, string $reason): void
    {
        $delivery = $this->delivery($content, $user);
        if ($delivery->status !== 'sent') {
            $delivery->update(['status' => 'skipped', 'failure_code' => $reason]);
        }
    }

    private function isPubliclyPublished(Model $content): bool
    {
        return match (true) {
            $content instanceof Job => $content->status === 'publish' && !$content->private,
            $content instanceof ProfessionalProject => $content->status === 'published' && $content->visibility === 'public',
            $content instanceof Startup => $content->status === 'published',
            $content instanceof ResearchRecord => $content->status === 'published' && !empty($content->published_at),
            default => false,
        };
    }

    private function preferenceCategory(Model $content): ?string
    {
        return match (true) {
            $content instanceof Job => 'jobs',
            $content instanceof ProfessionalProject => 'projects',
            $content instanceof Startup => 'startups',
            $content instanceof ResearchRecord => 'research',
            default => null,
        };
    }

    private function skills($skills): ?string
    {
        $value = collect($skills)->take(5)->map(fn ($skill) => $skill->title)->filter()->implode(', ');
        return $value !== '' ? $value : null;
    }

    private function jobSalary(Job $job): ?string
    {
        if ($job->payment_type === 'fixed_amount' && $job->fixed_salary) return handlePrice($job->fixed_salary);
        if ($job->payment_type === 'range' && ($job->min_salary || $job->max_salary)) {
            return trim(handlePrice($job->min_salary ?: 0) . ' – ' . handlePrice($job->max_salary ?: $job->min_salary));
        }
        return $job->payment_type === 'negotiable' ? trans('update.negotiable') : null;
    }

    private function label($value): ?string
    {
        if (!$value) return null;
        $key = 'update.' . $value;
        $translated = trans($key);

        return $translated === $key ? Str::headline((string) $value) : $translated;
    }
}
