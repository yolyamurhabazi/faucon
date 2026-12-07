<?php

namespace App\Http\Requests\Social;

use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

class StoreSocialPostRequest extends FormRequest
{
    public function authorize(): bool { return auth('web')->check() || auth('api')->check(); }
    public function rules(): array
    {
        $settings = app(\App\Services\Professional\ProfessionalSettingsService::class);
        return [
            'body' => ['nullable', 'string', 'max:10000', 'required_without_all:media,poll_options,upload_ids,link_url'],
            'language' => ['nullable', 'string', 'max:12', 'regex:/^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$/'],
            'visibility' => ['required', Rule::in(['public','connections','members','private'])],
            'lifecycle_status' => ['nullable', Rule::in(['published','draft'])],
            'comments_enabled' => ['nullable', 'boolean'], 'scheduled_at' => ['nullable', 'date', 'after:now'],
            'publisher_type' => ['nullable', Rule::in(['startup','project'])], 'publisher_public_id' => ['nullable', 'uuid'],
            'skill_ids' => ['nullable', 'array', 'max:10'], 'skill_ids.*' => ['uuid', 'distinct', 'exists:skills,public_id'],
            'media' => ['nullable', 'array', 'max:' . (int) $settings->get('social.max_media_per_post', 10)],
            'media.*' => ['file', 'max:' . ((int) $settings->get('social.max_video_size_mb', 2048) * 1024), 'mimes:jpg,jpeg,png,webp,gif,mp4,mov,webm,pdf,doc,docx,ppt,pptx,xls,xlsx'],
            'upload_ids' => ['nullable', 'array', 'max:' . (int) $settings->get('social.max_media_per_post', 10)],
            'upload_ids.*' => ['uuid'],
            'alt_text' => ['nullable', 'array'], 'alt_text.*' => ['nullable', 'string', 'max:500'],
            'poll_options' => ['nullable', 'array', 'min:2', 'max:6'], 'poll_options.*' => ['required', 'string', 'max:500'],
            'link_url' => ['nullable', 'url', 'max:2048', 'regex:/^https?:\/\//i'],
        ];
    }
}
