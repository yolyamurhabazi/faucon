{{ trans('auth.email_password_reset_title') }}

{{ trans('auth.email_password_reset_intro', ['email' => $email]) }}

{{ trans('auth.email_password_reset_action') }}:
{{ $resetUrl }}

{{ trans('auth.email_password_reset_expires', ['minutes' => $expiresInMinutes]) }}

{{ trans('auth.email_security_notice_title') }}
{{ trans('auth.email_password_reset_security_notice') }}

{{ trans('notification.email_ignore_msg') }}

{{ $generalSettings['site_name'] ?? config('app.name', 'FAUCON TECH') }} — {{ url('/') }}
