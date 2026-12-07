{{ $confirm['title'] }}

{{ trans('auth.email_verification_intro', ['email' => $confirm['email'], 'site' => $confirm['site_name']]) }}

{{ trans('auth.email_verification_code_label') }}: {{ $confirm['code'] }}
{{ trans('auth.email_verification_expires', ['minutes' => $confirm['expires_in_minutes']]) }}

{{ trans('auth.email_verification_action') }}:
{{ $confirm['action_url'] }}

{{ trans('auth.email_security_notice_title') }}
{{ trans('auth.email_verification_security_notice') }}

{{ trans('notification.email_ignore_msg') }}

{{ $confirm['site_name'] }} — {{ url('/') }}
