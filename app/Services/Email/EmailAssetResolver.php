<?php

namespace App\Services\Email;

use Illuminate\Support\Str;

class EmailAssetResolver
{
    private const IMAGE_MIMES = [
        'image/jpeg', 'image/png', 'image/gif', 'image/webp',
    ];

    private const ATTACHMENT_MIMES = [
        'image/jpeg', 'image/png', 'image/gif', 'image/webp',
        'application/pdf', 'text/plain', 'text/csv',
        'application/msword',
        'application/vnd.openxmlformats-officedocument.wordprocessingml.document',
        'application/vnd.ms-excel',
        'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
        'application/vnd.ms-powerpoint',
        'application/vnd.openxmlformats-officedocument.presentationml.presentation',
        'application/zip', 'application/x-zip-compressed',
    ];

    public function image($value, ?string $defaultAlt = null): ?array
    {
        $source = is_array($value) ? ($value['source'] ?? $value['url'] ?? $value['path'] ?? null) : $value;
        $alt = is_array($value) ? ($value['alt'] ?? $defaultAlt) : $defaultAlt;

        if (!is_string($source) || trim($source) === '') {
            return null;
        }

        $source = trim($source);
        $localPath = $this->localPath($source);
        if ($localPath) {
            $mime = $this->mime($localPath);
            if (!in_array($mime, self::IMAGE_MIMES, true)) {
                return null;
            }

            return [
                'url' => $this->publicUrl($localPath),
                'path' => $localPath,
                'mime' => $mime,
                'alt' => $this->cleanLabel($alt ?: pathinfo($localPath, PATHINFO_FILENAME)),
            ];
        }

        if (!$this->safeRemoteUrl($source)) {
            return null;
        }

        return [
            'url' => $source,
            'path' => null,
            'mime' => null,
            'alt' => $this->cleanLabel($alt ?: trans('transactional_email.content_image_alt')),
        ];
    }

    public function attachments(array $items): array
    {
        if (!config('mail.content_attachments_enabled')) {
            return [];
        }

        $maximum = max(1, (int) config('mail.max_attachment_kilobytes', 10240)) * 1024;
        $maximumTotal = max($maximum, (int) config('mail.max_total_attachment_kilobytes', 20480) * 1024);
        $total = 0;
        $resolved = [];

        foreach (array_slice($items, 0, 5) as $item) {
            $source = is_array($item) ? ($item['path'] ?? $item['source'] ?? null) : $item;
            if (!is_string($source) || !($path = $this->localPath($source))) {
                continue;
            }

            $size = filesize($path) ?: 0;
            $mime = $this->mime($path);
            if ($size < 1 || $size > $maximum || ($total + $size) > $maximumTotal || !in_array($mime, self::ATTACHMENT_MIMES, true)) {
                continue;
            }

            $name = is_array($item) ? ($item['name'] ?? basename($path)) : basename($path);
            $name = $this->safeFilename($name, $path);
            $resolved[$path] = compact('path', 'name', 'mime', 'size');
            $total += $size;
        }

        return array_values($resolved);
    }

    private function localPath(string $source): ?string
    {
        $candidates = [];
        $parsedPath = parse_url($source, PHP_URL_PATH);
        $scheme = strtolower((string) parse_url($source, PHP_URL_SCHEME));
        if (in_array($scheme, ['http', 'https'], true)) {
            $sourceHost = strtolower((string) parse_url($source, PHP_URL_HOST));
            $applicationHost = strtolower((string) parse_url((string) config('app.url'), PHP_URL_HOST));
            if ($sourceHost === '' || $applicationHost === '' || $sourceHost !== $applicationHost) {
                return null;
            }
        }

        if ($this->isAbsolutePath($source)) {
            $candidates[] = $source;
        }

        if (is_string($parsedPath) && $parsedPath !== '') {
            $relative = ltrim(rawurldecode($parsedPath), '/\\');
            $candidates[] = public_path($relative);
            $candidates[] = storage_path('app/' . $relative);
            $this->addLegacyStoreCandidate($candidates, $relative);
        } else {
            $relative = ltrim($source, '/\\');
            $candidates[] = public_path($relative);
            $candidates[] = storage_path('app/' . $relative);
            $this->addLegacyStoreCandidate($candidates, $relative);
        }

        foreach (array_unique($candidates) as $candidate) {
            $real = realpath($candidate);
            if ($real && is_file($real) && $this->insideAllowedRoot($real)) {
                return $real;
            }
        }

        return null;
    }

    private function addLegacyStoreCandidate(array &$candidates, string $relative): void
    {
        $normalized = str_replace('\\', '/', $relative);
        if (Str::startsWith($normalized, 'store/')) {
            $candidates[] = storage_path('app/' . Str::after($normalized, 'store/'));
        }
    }

    private function insideAllowedRoot(string $path): bool
    {
        $path = $this->normalizePath($path);
        foreach ([public_path(), storage_path('app')] as $root) {
            $realRoot = realpath($root);
            if ($realRoot && Str::startsWith($path, $this->normalizePath($realRoot) . DIRECTORY_SEPARATOR)) {
                return true;
            }
        }

        return false;
    }

    private function publicUrl(string $path): ?string
    {
        $root = realpath(public_path());
        if (!$root || !Str::startsWith($this->normalizePath($path), $this->normalizePath($root) . DIRECTORY_SEPARATOR)) {
            return null;
        }

        $relative = str_replace(DIRECTORY_SEPARATOR, '/', substr($path, strlen($root)));

        return url($relative);
    }

    private function safeRemoteUrl(string $source): bool
    {
        if (!filter_var($source, FILTER_VALIDATE_URL)) {
            return false;
        }

        return in_array(strtolower((string) parse_url($source, PHP_URL_SCHEME)), ['http', 'https'], true);
    }

    private function isAbsolutePath(string $path): bool
    {
        return Str::startsWith($path, ['/', '\\']) || (bool) preg_match('/^[A-Za-z]:[\\\\\/]/', $path);
    }

    private function mime(string $path): string
    {
        return (string) (function_exists('mime_content_type') ? mime_content_type($path) : 'application/octet-stream');
    }

    private function safeFilename($name, string $path): string
    {
        $name = $this->cleanLabel((string) $name);
        $extension = strtolower(pathinfo($path, PATHINFO_EXTENSION));
        if ($name === '') {
            $name = 'attachment';
        }
        if ($extension !== '' && strtolower(pathinfo($name, PATHINFO_EXTENSION)) !== $extension) {
            $name .= '.' . $extension;
        }

        return Str::limit($name, 120, '');
    }

    private function cleanLabel(string $value): string
    {
        return trim(preg_replace('/[\x00-\x1F\x7F]+/u', '', strip_tags($value)));
    }

    private function normalizePath(string $path): string
    {
        $path = rtrim(str_replace(['/', '\\'], DIRECTORY_SEPARATOR, $path), DIRECTORY_SEPARATOR);

        return DIRECTORY_SEPARATOR === '\\' ? strtolower($path) : $path;
    }
}
