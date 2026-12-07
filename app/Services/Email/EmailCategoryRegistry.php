<?php

namespace App\Services\Email;

use App\Models\NotificationTemplate;
use Illuminate\Support\Str;

class EmailCategoryRegistry
{
    private const CATEGORY_ALIASES = [
        'admin' => 'administration',
        'user' => 'account',
        'course' => 'learning',
        'financial' => 'finance',
        'sale_purchase' => 'finance',
        'plans' => 'finance',
        'appointment' => 'meeting',
        'quiz' => 'assessment',
        'store' => 'commerce',
        'assignment' => 'learning',
        'topic' => 'community',
        'blog' => 'community',
        'reminders' => 'reminder',
        'installments' => 'finance',
        'gifts' => 'reward',
        'upcoming' => 'learning',
        'bundles' => 'learning',
        'registration_bonus' => 'reward',
        'registration_package' => 'account',
        'misc' => 'system',
        'forms' => 'administration',
        'attendance' => 'learning',
        'events' => 'event',
        'jobs' => 'career',
    ];

    private const TEMPLATE_OVERRIDES = [
        'new_certificate' => 'certificate',
        'contact_message_submission' => 'support',
        'contact_message_submission_for_admin' => 'support',
        'support_message' => 'support',
        'support_message_admin' => 'support',
        'support_message_replied' => 'support',
        'support_message_replied_admin' => 'support',
    ];

    private const HIGHLIGHT_KEYS = [
        '[ticket_code]' => 'transactional_email.highlight_ticket_code',
        '[discount_code]' => 'transactional_email.highlight_discount_code',
        '[amount]' => 'transactional_email.highlight_amount',
        '[q.result]' => 'transactional_email.highlight_result',
        '[assignment_grade]' => 'transactional_email.highlight_grade',
        '[c.title]' => 'transactional_email.highlight_course',
        '[job_title]' => 'transactional_email.highlight_job',
        '[event_title]' => 'transactional_email.highlight_event',
        '[session_title]' => 'transactional_email.highlight_session',
    ];

    public static function categoryFor(?string $template): string
    {
        if (empty($template)) {
            return 'system';
        }

        if (isset(self::TEMPLATE_OVERRIDES[$template])) {
            return self::TEMPLATE_OVERRIDES[$template];
        }

        foreach (NotificationTemplate::$notificationTemplateAssignSetting as $group => $templates) {
            if (in_array($template, $templates, true)) {
                return self::CATEGORY_ALIASES[$group] ?? 'system';
            }
        }

        if (Str::contains($template, ['research', 'publication', 'editorial'])) {
            return 'research';
        }

        if (Str::contains($template, ['reminder', 'expired', 'overdue'])) {
            return 'reminder';
        }

        return 'system';
    }

    public static function present(array $notification): array
    {
        $template = $notification['template'] ?? null;
        $category = $notification['category'] ?? self::categoryFor($template);
        $definitions = self::definitions();

        if (!isset($definitions[$category])) {
            $category = 'system';
        }

        $definition = $definitions[$category];
        $message = (string) ($notification['message'] ?? '');
        $cleanMessage = clean($message);
        $plainMessage = trim(preg_replace('/\n{3,}/', "\n\n", html_entity_decode(
            strip_tags(str_ireplace(['<br>', '<br/>', '<br />', '</p>'], ["\n", "\n", "\n", "\n"], $cleanMessage)),
            ENT_QUOTES | ENT_HTML5,
            'UTF-8'
        )));

        $title = trim(strip_tags((string) ($notification['title'] ?? trans('transactional_email.default_title'))));
        $actionUrl = self::resolveActionUrl($notification, $category);

        return array_merge($notification, $definition, [
            'category' => $category,
            'title' => $title !== '' ? $title : trans('transactional_email.default_title'),
            'message_html' => $cleanMessage,
            'message_text' => $plainMessage,
            'preheader' => self::preheader($notification, $plainMessage),
            'action_url' => $actionUrl,
            'action_label' => $notification['action_label'] ?? trans($definition['action_key']),
            'highlights' => self::highlights((array) ($notification['options'] ?? [])),
            'content_badge' => self::cleanText($notification['content_badge'] ?? null, 80),
            'content_title' => self::cleanText($notification['content_title'] ?? null, 180),
            'content_summary' => self::cleanText($notification['content_summary'] ?? null, 700),
            'content_icon' => self::cleanText($notification['content_icon'] ?? null, 12),
            'content_meta' => self::contentMeta((array) ($notification['content_meta'] ?? [])),
            'content_image' => $notification['content_image'] ?? null,
            'attachments' => array_slice((array) ($notification['attachments'] ?? []), 0, 5),
            'unsubscribe_url' => self::safeUrl($notification['unsubscribe_url'] ?? null),
            'unsubscribe_reason' => self::cleanText(
                $notification['unsubscribe_reason'] ?? trans($category === 'newsletter'
                    ? 'transactional_email.newsletter_reason'
                    : 'transactional_email.discovery_reason'),
                240
            ),
        ]);
    }

    public static function fallbackContent(string $template, array $options): array
    {
        if ($template === 'new_certificate') {
            $course = trim(strip_tags((string) ($options['[c.title]'] ?? trans('transactional_email.your_learning'))));

            return [
                trans('transactional_email.certificate_title'),
                trans('transactional_email.certificate_message', ['course' => $course]),
            ];
        }

        $translationKey = 'admin/main.notification_' . $template;
        $translatedTitle = trans($translationKey);
        $title = $translatedTitle === $translationKey
            ? Str::headline(str_replace(['notification_', '_'], ['', ' '], $template))
            : $translatedTitle;

        $details = collect($options)
            ->except('[link]')
            ->filter(fn ($value) => is_scalar($value) && trim(strip_tags((string) $value)) !== '')
            ->map(fn ($value) => trim(strip_tags((string) $value)))
            ->unique()
            ->take(4)
            ->implode(' — ');

        $message = trans('transactional_email.fallback_message', ['title' => $title]);
        if ($details !== '') {
            $message .= "\n" . trans('transactional_email.fallback_details', ['details' => $details]);
        }

        return [$title, $message];
    }

    private static function definitions(): array
    {
        return [
            'system' => self::definition('system', '#0170ff', '#f0f6ff'),
            'administration' => self::definition('administration', '#475569', '#f1f5f9'),
            'account' => self::definition('account', '#0170ff', '#f0f6ff'),
            'security' => self::definition('security', '#0170ff', '#f0f6ff'),
            'learning' => self::definition('learning', '#0d8f61', '#ecfdf5'),
            'assessment' => self::definition('assessment', '#0d8f61', '#ecfdf5'),
            'certificate' => self::definition('certificate', '#a66b00', '#fff8e6'),
            'finance' => self::definition('finance', '#6d4aff', '#f3f0ff'),
            'meeting' => self::definition('meeting', '#0f7d8c', '#ecfeff'),
            'commerce' => self::definition('commerce', '#b45309', '#fff7ed'),
            'career' => self::definition('career', '#0369a1', '#f0f9ff'),
            'project' => self::definition('project', '#7c3aed', '#f5f3ff'),
            'startup' => self::definition('startup', '#047857', '#ecfdf5'),
            'community' => self::definition('community', '#a21caf', '#fdf4ff'),
            'event' => self::definition('event', '#c2410c', '#fff7ed'),
            'reward' => self::definition('reward', '#a66b00', '#fff8e6'),
            'reminder' => self::definition('reminder', '#c15f00', '#fff7ed'),
            'support' => self::definition('support', '#0f7d8c', '#ecfeff'),
            'research' => self::definition('research', '#4338ca', '#eef2ff'),
            'message' => self::definition('message', '#0170ff', '#f0f6ff'),
            'newsletter' => self::definition('newsletter', '#0170ff', '#f0f6ff'),
        ];
    }

    private static function definition(string $category, string $accent, string $softBackground): array
    {
        return [
            'category_label' => trans('transactional_email.category_' . $category),
            'category_description' => trans('transactional_email.category_' . $category . '_description'),
            'accent_color' => $accent,
            'soft_background' => $softBackground,
            'action_key' => 'transactional_email.action_' . $category,
        ];
    }

    private static function resolveActionUrl(array $notification, string $category): ?string
    {
        $explicit = self::safeUrl($notification['action_url'] ?? null);
        if ($explicit) {
            return $explicit;
        }

        $optionUrl = self::safeUrl($notification['options']['[link]'] ?? null);
        if ($optionUrl) {
            return $optionUrl;
        }

        if (!empty($notification['external_recipient'])) {
            return null;
        }

        $paths = [
            'certificate' => '/panel/certificates/my-achievements',
            'research' => '/research',
            'career' => '/jobs',
            'commerce' => '/products',
            'newsletter' => null,
        ];

        $path = $paths[$category] ?? '/panel/notifications';

        return $path ? url($path) : null;
    }

    private static function safeUrl($url): ?string
    {
        if (!is_string($url) || trim($url) === '') {
            return null;
        }

        $url = trim($url);
        if (Str::startsWith($url, '/')) {
            return url($url);
        }

        $scheme = mb_strtolower((string) parse_url($url, PHP_URL_SCHEME));

        return in_array($scheme, ['http', 'https'], true) ? $url : null;
    }

    private static function highlights(array $options): array
    {
        $highlights = [];

        foreach (self::HIGHLIGHT_KEYS as $key => $labelKey) {
            $value = $options[$key] ?? null;
            if (is_scalar($value) && trim(strip_tags((string) $value)) !== '') {
                $highlights[] = [
                    'label' => trans($labelKey),
                    'value' => trim(strip_tags((string) $value)),
                ];
            }
        }

        return array_slice($highlights, 0, 3);
    }

    private static function preheader(array $notification, string $plainMessage): string
    {
        $preheader = trim(strip_tags((string) ($notification['preheader'] ?? $plainMessage)));

        return Str::limit($preheader !== '' ? $preheader : trans('transactional_email.default_preheader'), 130, '…');
    }

    private static function contentMeta(array $items): array
    {
        return collect($items)
            ->map(function ($value, $label) {
                if (is_array($value)) {
                    $label = $value['label'] ?? $label;
                    $value = $value['value'] ?? null;
                }

                $label = self::cleanText($label, 80);
                $value = self::cleanText($value, 180);

                return $label && $value ? compact('label', 'value') : null;
            })
            ->filter()
            ->take(6)
            ->values()
            ->all();
    }

    private static function cleanText($value, int $limit): ?string
    {
        if (!is_scalar($value)) {
            return null;
        }

        $value = trim(preg_replace('/\s+/u', ' ', html_entity_decode(strip_tags((string) $value), ENT_QUOTES | ENT_HTML5, 'UTF-8')));

        return $value === '' ? null : Str::limit($value, $limit, '…');
    }
}
