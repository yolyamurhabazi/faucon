<?php

namespace App\Http\Requests\Social;

use Illuminate\Foundation\Http\FormRequest;

class StoreProfessionalCommentRequest extends FormRequest
{
    public function authorize(): bool
    {
        return auth('web')->check();
    }

    protected function prepareForValidation(): void
    {
        $body = trim((string) $this->input('body', ''));
        $this->merge(['body' => $body !== '' ? $body : null]);
    }

    public function rules(): array
    {
        return [
            'body' => ['nullable', 'string', 'max:5000', 'required_without:gif_url'],
            'gif_url' => ['nullable', 'url:https', 'max:2048', 'required_without:body'],
            'parent_id' => ['nullable', 'integer', 'exists:professional_comments,id'],
            'parent_public_id' => ['nullable', 'uuid', 'exists:professional_comments,public_id'],
        ];
    }

    public function withValidator($validator): void
    {
        $validator->after(function ($validator) {
            $url = $this->input('gif_url');
            if (!$url) {
                return;
            }

            $host = strtolower((string) parse_url($url, PHP_URL_HOST));
            $allowedHosts = config('services.social.gif_allowed_hosts', ['media.tenor.com']);
            $allowed = collect($allowedHosts)->contains(fn ($allowedHost) =>
                $host === strtolower($allowedHost) || str_ends_with($host, '.'.strtolower($allowedHost))
            );

            if (!$allowed) {
                $validator->errors()->add('gif_url', trans('social.invalid_gif'));
            }
        });
    }
}
