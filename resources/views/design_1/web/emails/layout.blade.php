@php
    $emailSiteName = $generalSettings['site_name'] ?? config('app.name', 'FAUCON TECH');
    $emailLocale = str_replace('_', '-', app()->getLocale());
    $emailDirection = in_array(app()->getLocale(), ['ar', 'fa', 'ur'], true) ? 'rtl' : 'ltr';
    $emailLogoSource = url('/assets/brand/faucon-tech-logo.png');
    $emailFontRegular = url('/assets/default/fonts/montserrat-regular.woff2');
    $emailFontMedium = url('/assets/default/fonts/montserrat-medium.woff2');
    $emailFontBold = url('/assets/default/fonts/montserrat-bold.woff2');
@endphp
<!doctype html>
<html lang="{{ $emailLocale }}" dir="{{ $emailDirection }}" xmlns="http://www.w3.org/1999/xhtml">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="color-scheme" content="light">
    <meta name="supported-color-schemes" content="light">
    <title>{{ $emailSiteName }}</title>
    <style>
        @font-face { font-family: 'Montserrat'; font-style: normal; font-weight: 400; src: url('{{ $emailFontRegular }}') format('woff2'); }
        @font-face { font-family: 'Montserrat'; font-style: normal; font-weight: 600; src: url('{{ $emailFontMedium }}') format('woff2'); }
        @font-face { font-family: 'Montserrat'; font-style: normal; font-weight: 700; src: url('{{ $emailFontBold }}') format('woff2'); }
        html, body { margin: 0 !important; padding: 0 !important; width: 100% !important; background: #f5f8f9; }
        body, table, td, a, p, div, span { font-family: 'Montserrat', 'Segoe UI', Arial, Helvetica, sans-serif; }
        table { border-collapse: collapse; border-spacing: 0; mso-table-lspace: 0; mso-table-rspace: 0; }
        img { border: 0; display: block; height: auto; line-height: 100%; outline: none; text-decoration: none; }
        a { color: #0170ff; }
        .email-preheader { color: transparent; display: none !important; font-size: 1px; line-height: 1px; max-height: 0; max-width: 0; opacity: 0; overflow: hidden; visibility: hidden; }
        .email-shell { max-width: 640px; width: 100%; }
        .email-card { background: #ffffff; border: 1px solid #e9edf3; border-radius: 18px; box-shadow: 0 8px 30px rgba(14, 33, 69, 0.08); overflow: hidden; }
        .email-brand { background: #ffffff; border-bottom: 1px solid #e9edf3; padding: 26px 44px 22px; }
        .email-brand img { max-height: 58px; max-width: 190px; width: auto; }
        .bodyContent { color: #42526b; font-size: 15px; line-height: 1.7; padding: 40px 44px; text-align: {{ $emailDirection === 'rtl' ? 'right' : 'left' }}; }
        .bodyContent h1, .bodyContent .h1 { color: #0e2145; font-size: 26px; font-weight: 700; letter-spacing: -0.3px; line-height: 1.3; margin: 0 0 16px; text-align: {{ $emailDirection === 'rtl' ? 'right' : 'left' }}; }
        .bodyContent h2 { color: #0e2145; font-size: 18px; line-height: 1.4; margin: 24px 0 10px; }
        .bodyContent p { margin: 0 0 18px; }
        .email-eyebrow { color: #0170ff; font-size: 12px; font-weight: 700; letter-spacing: 1px; margin-bottom: 10px !important; text-transform: uppercase; }
        .email-code-box { background: #f0f6ff; border: 1px solid #cfe2ff; border-radius: 14px; margin: 26px 0; padding: 22px 18px; text-align: center; }
        .email-code-label { color: #62718a; font-size: 12px; font-weight: 700; letter-spacing: 0.8px; text-transform: uppercase; }
        .email-code { color: #0e2145; font-family: Consolas, Monaco, 'Courier New', monospace !important; font-size: 34px; font-weight: 800; letter-spacing: 8px; line-height: 1.2; margin: 10px 0 8px; }
        .email-code-meta { color: #62718a; font-size: 13px; }
        .email-button-table { margin: 0 auto 24px; }
        .email-button-cell { background: #0170ff; border-radius: 10px; text-align: center; }
        .email-button { color: #ffffff !important; display: inline-block; font-size: 15px; font-weight: 700; line-height: 20px; min-width: 230px; padding: 14px 24px; text-decoration: none; }
        .email-divider { border-top: 1px solid #e9edf3; margin: 26px 0; }
        .email-notice { background: #fafcff; border: 1px solid #e9edf3; border-radius: 12px; color: #62718a; font-size: 13px; line-height: 1.6; margin: 24px 0; padding: 16px 18px; }
        .email-notice strong { color: #0e2145; }
        .email-fallback { color: #718096; font-size: 12px; line-height: 1.6; }
        .email-fallback a { word-break: break-all; }
        .email-footer { color: #718096; font-size: 12px; line-height: 1.6; padding: 24px 28px 34px; text-align: center; }
        .email-footer a { color: #42526b; display: inline-block; margin: 0 8px 6px; text-decoration: underline; }
        .email-footer-brand { color: #0e2145; font-weight: 700; margin-bottom: 8px; }

        @media only screen and (max-width: 680px) {
            .email-outer-padding { padding: 16px 10px !important; }
            .email-brand { padding: 22px 24px 18px !important; }
            .bodyContent { font-size: 15px !important; padding: 30px 24px !important; }
            .bodyContent h1, .bodyContent .h1 { font-size: 23px !important; }
            .email-code { font-size: 30px !important; letter-spacing: 6px !important; }
            .email-button-table, .email-button-cell, .email-button { width: 100% !important; }
            .email-button { box-sizing: border-box; min-width: 0 !important; }
        }
    </style>
</head>
<body>
<div class="email-preheader">@yield('preheader', trans('auth.email_default_preheader'))</div>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0" style="background:#f5f8f9;">
    <tr>
        <td class="email-outer-padding" align="center" style="padding:32px 16px;">
            <table role="presentation" class="email-shell" width="640" cellpadding="0" cellspacing="0" border="0">
                <tr>
                    <td class="email-card" style="background:#ffffff;border:1px solid #e9edf3;border-radius:18px;overflow:hidden;">
                        <table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">
                            <tr>
                                <td class="email-brand" align="left" style="background:#ffffff;border-bottom:1px solid #e9edf3;padding:26px 44px 22px;">
                                    <a href="{{ url('/') }}" target="_blank" rel="noopener" aria-label="{{ $emailSiteName }}">
                                        <img src="{{ $emailLogoSource }}" width="190" alt="{{ $emailSiteName }}" style="display:block;max-height:58px;max-width:190px;width:auto;">
                                    </a>
                                </td>
                            </tr>
                            <tr>
                                @yield('body')
                            </tr>
                        </table>
                    </td>
                </tr>
                <tr>
                    <td class="email-footer" align="center" style="color:#718096;font-size:12px;line-height:1.6;padding:24px 28px 34px;text-align:center;">
                        @yield('cancel')
                        <div class="email-footer-brand">{{ $emailSiteName }}</div>
                        <div>
                            <a href="{{ url('/') }}" target="_blank" rel="noopener">{{ trans('auth.email_footer_home') }}</a>
                            <a href="{{ url('/courses') }}" target="_blank" rel="noopener">{{ trans('auth.email_footer_courses') }}</a>
                            <a href="{{ url('/research') }}" target="_blank" rel="noopener">{{ trans('auth.email_footer_research') }}</a>
                            <a href="{{ url('/contact') }}" target="_blank" rel="noopener">{{ trans('auth.email_footer_support') }}</a>
                        </div>
                        <div style="margin-top:6px;">&copy; {{ date('Y') }} {{ $emailSiteName }}. {{ trans('auth.email_footer_rights') }}</div>
                    </td>
                </tr>
            </table>
        </td>
    </tr>
</table>
</body>
</html>
