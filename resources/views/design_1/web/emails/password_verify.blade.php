@extends('design_1.web.emails.layout')

@section('preheader', trans('auth.email_password_reset_preheader'))

@section('body')
    <td valign="top" class="bodyContent" style="color:#42526b;font-size:15px;line-height:1.7;padding:40px 44px;text-align:left;">
        <p class="email-eyebrow">{{ trans('auth.email_security_label') }}</p>
        <h1 class="h1">{{ trans('auth.email_password_reset_title') }}</h1>

        <p>{{ trans('auth.email_password_reset_intro', ['email' => $email]) }}</p>

        <table role="presentation" class="email-button-table" cellpadding="0" cellspacing="0" border="0" align="center" style="margin-top:28px;">
            <tr>
                <td class="email-button-cell" align="center" style="background:#0170ff;border-radius:10px;">
                    <a class="email-button" href="{{ $resetUrl }}" target="_blank" rel="noopener" style="color:#ffffff;display:inline-block;font-size:15px;font-weight:700;line-height:20px;min-width:230px;padding:14px 24px;text-decoration:none;">
                        {{ trans('auth.email_password_reset_action') }}
                    </a>
                </td>
            </tr>
        </table>

        <p style="text-align:center;color:#62718a;font-size:13px;">{{ trans('auth.email_password_reset_expires', ['minutes' => $expiresInMinutes]) }}</p>

        <div class="email-notice" style="background:#fafcff;border:1px solid #e9edf3;border-radius:12px;color:#62718a;font-size:13px;line-height:1.6;margin:24px 0;padding:16px 18px;">
            <strong>{{ trans('auth.email_security_notice_title') }}</strong><br>
            {{ trans('auth.email_password_reset_security_notice') }}
        </div>

        <div class="email-divider" style="border-top:1px solid #e9edf3;margin:26px 0;"></div>

        <p class="email-fallback" style="color:#718096;font-size:12px;line-height:1.6;">
            {{ trans('auth.email_password_reset_fallback') }}<br>
            <a href="{{ $resetUrl }}" target="_blank" rel="noopener" style="color:#0170ff;word-break:break-all;">{{ $resetUrl }}</a>
        </p>

        <p class="email-fallback" style="color:#718096;font-size:12px;line-height:1.6;margin-bottom:0;">{{ trans('notification.email_ignore_msg') }}</p>
    </td>
@endsection
