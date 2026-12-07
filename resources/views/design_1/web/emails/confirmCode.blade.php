@extends('design_1.web.emails.layout')

@section('preheader', trans('auth.email_verification_preheader', ['code' => $confirm['code']]))

@section('body')
    <td valign="top" class="bodyContent" style="color:#42526b;font-size:15px;line-height:1.7;padding:40px 44px;text-align:left;">
        <p class="email-eyebrow">{{ trans('auth.email_security_label') }}</p>
        <h1 class="h1">{{ $confirm['title'] }}</h1>

        <p>{{ trans('auth.email_verification_intro', ['email' => $confirm['email'], 'site' => $confirm['site_name']]) }}</p>

        <div class="email-code-box" style="background:#f0f6ff;border:1px solid #cfe2ff;border-radius:14px;margin:26px 0;padding:22px 18px;text-align:center;">
            <div class="email-code-label">{{ trans('auth.email_verification_code_label') }}</div>
            <div class="email-code" role="text" aria-label="{{ trans('auth.email_verification_code_aria', ['code' => $confirm['code']]) }}">{{ $confirm['code'] }}</div>
            <div class="email-code-meta">{{ trans('auth.email_verification_expires', ['minutes' => $confirm['expires_in_minutes']]) }}</div>
        </div>

        <p style="text-align:center;">{{ trans('auth.email_verification_choice') }}</p>

        <table role="presentation" class="email-button-table" cellpadding="0" cellspacing="0" border="0" align="center">
            <tr>
                <td class="email-button-cell" align="center" style="background:#0170ff;border-radius:10px;">
                    <a class="email-button" href="{{ $confirm['action_url'] }}" target="_blank" rel="noopener" style="color:#ffffff;display:inline-block;font-size:15px;font-weight:700;line-height:20px;min-width:230px;padding:14px 24px;text-decoration:none;">
                        {{ trans('auth.email_verification_action') }}
                    </a>
                </td>
            </tr>
        </table>

        <div class="email-notice" style="background:#fafcff;border:1px solid #e9edf3;border-radius:12px;color:#62718a;font-size:13px;line-height:1.6;margin:24px 0;padding:16px 18px;">
            <strong>{{ trans('auth.email_security_notice_title') }}</strong><br>
            {{ trans('auth.email_verification_security_notice') }}
        </div>

        <div class="email-divider" style="border-top:1px solid #e9edf3;margin:26px 0;"></div>

        <p class="email-fallback" style="color:#718096;font-size:12px;line-height:1.6;">
            {{ trans('auth.email_verification_fallback') }}<br>
            <a href="{{ $confirm['action_url'] }}" target="_blank" rel="noopener" style="color:#0170ff;word-break:break-all;">{{ $confirm['action_url'] }}</a>
        </p>

        <p class="email-fallback" style="color:#718096;font-size:12px;line-height:1.6;margin-bottom:0;">{{ trans('notification.email_ignore_msg') }}</p>
    </td>
@endsection
