<?php

declare(strict_types=1);

$root = dirname(__DIR__);
$tracked = shell_exec('git -C '.escapeshellarg($root).' ls-files -z --cached --others --exclude-standard');

if ($tracked === null) {
    fwrite(STDERR, "Unable to list tracked files.\n");
    exit(1);
}

$ignoredExtensions = ['ico', 'jpg', 'jpeg', 'png', 'gif', 'webp', 'woff', 'woff2', 'ttf', 'eot', 'mp4', 'pdf', 'zip'];
$ignoredFiles = ['composer.lock', 'package-lock.json', 'scripts/check-secrets.php'];
$privateKeyPattern = '/-----BEGIN (?:RSA |EC |DSA |OPENSSH )?PRIVATE KEY-----/';
$assignmentPattern = '/(?<![A-Z0-9_])(?:APP_KEY|JWT_SECRET|MAIL_PASSWORD|AWS_SECRET_ACCESS_KEY|PUSHER_APP_SECRET|MEILISEARCH_KEY)\s*=\s*["\']?([^\s"\']+)/';
$findings = [];

foreach (array_filter(explode("\0", $tracked)) as $relativePath) {
    $normalized = str_replace('\\', '/', $relativePath);
    if (in_array($normalized, $ignoredFiles, true) || str_starts_with($normalized, 'public/build/')) {
        continue;
    }

    $extension = strtolower(pathinfo($normalized, PATHINFO_EXTENSION));
    if (in_array($extension, $ignoredExtensions, true)) {
        continue;
    }

    $absolutePath = $root.DIRECTORY_SEPARATOR.str_replace('/', DIRECTORY_SEPARATOR, $normalized);
    if (!is_file($absolutePath) || filesize($absolutePath) > 2_000_000) {
        continue;
    }

    $lines = file($absolutePath, FILE_IGNORE_NEW_LINES);
    if ($lines === false) {
        continue;
    }

    foreach ($lines as $lineNumber => $line) {
        if (preg_match($privateKeyPattern, $line)) {
            $findings[] = $normalized.':'.($lineNumber + 1).' contains a private key marker';
            continue;
        }

        if (preg_match($assignmentPattern, $line, $matches)) {
            $value = strtolower(trim($matches[1]));
            $isPlaceholder = false;
            foreach (['changeme', 'example', 'placeholder', 'app-key', 'app-secret', 'dummy'] as $placeholder) {
                $isPlaceholder = $isPlaceholder || str_contains($value, $placeholder);
            }
            if (!in_array($value, ['', 'null', 'false'], true)
                && !$isPlaceholder
                && !str_contains($value, '${')) {
                $findings[] = $normalized.':'.($lineNumber + 1).' contains a non-placeholder secret assignment';
            }
        }
    }
}

if ($findings !== []) {
    fwrite(STDERR, "Potential secrets detected (values intentionally hidden):\n - ".implode("\n - ", $findings)."\n");
    exit(1);
}

fwrite(STDOUT, "Secret scan passed for tracked source files.\n");
