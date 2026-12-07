<?php

namespace App\Services\Meetings;

use Illuminate\Support\Facades\Http;
use RuntimeException;

class BigBlueButtonService
{
    public function createMeeting(object $session): void
    {
        $response = Http::accept('application/xml')
            ->connectTimeout(5)
            ->timeout(15)
            ->retry(2, 250, throw: false)
            ->get($this->signedUrl('create', [
                'meetingID' => (string) $session->id,
                'name' => (string) $session->title,
                'attendeePW' => (string) $session->api_secret,
                'moderatorPW' => (string) $session->moderator_secret,
                'duration' => (int) $session->duration,
            ]));

        if (!$response->successful()) {
            throw new RuntimeException('BigBlueButton did not accept the meeting request.');
        }

        $xml = simplexml_load_string($response->body(), options: LIBXML_NONET);

        if (!$xml || strtoupper((string) $xml->returncode) !== 'SUCCESS') {
            throw new RuntimeException('BigBlueButton returned an invalid meeting response.');
        }
    }

    public function joinUrl(object $session, object $user, bool $moderator): string
    {
        return $this->signedUrl('join', [
            'meetingID' => (string) $session->id,
            'fullName' => (string) $user->full_name,
            'password' => (string) ($moderator ? $session->moderator_secret : $session->api_secret),
            'redirect' => 'true',
        ]);
    }

    private function signedUrl(string $action, array $parameters): string
    {
        [$baseUrl, $secret] = $this->credentials();
        $query = http_build_query($parameters, '', '&', PHP_QUERY_RFC3986);
        $checksum = sha1($action.$query.$secret);

        return $baseUrl.'/'.$action.'?'.$query.'&checksum='.$checksum;
    }

    private function credentials(): array
    {
        $features = getFeaturesSettings();
        $baseUrl = trim((string) ($features['bigbluebutton_server_base_url'] ?? ''))
            ?: trim((string) config('bigbluebutton.BBB_SERVER_BASE_URL'));
        $secret = trim((string) ($features['bigbluebutton_security_salt'] ?? ''))
            ?: trim((string) config('bigbluebutton.BBB_SECURITY_SALT'));

        if (!$baseUrl || !$secret || !filter_var($baseUrl, FILTER_VALIDATE_URL)) {
            throw new RuntimeException('BigBlueButton is not configured.');
        }

        $scheme = strtolower((string) parse_url($baseUrl, PHP_URL_SCHEME));
        if (!in_array($scheme, ['http', 'https'], true) || (app()->environment('production') && $scheme !== 'https')) {
            throw new RuntimeException('BigBlueButton requires a valid HTTPS endpoint in production.');
        }

        $baseUrl = rtrim($baseUrl, '/');
        if (!str_ends_with($baseUrl, '/api')) {
            $baseUrl .= '/api';
        }

        return [$baseUrl, $secret];
    }
}
