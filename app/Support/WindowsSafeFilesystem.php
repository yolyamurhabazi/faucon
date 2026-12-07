<?php

namespace App\Support;

use Illuminate\Filesystem\Filesystem;
use RuntimeException;

class WindowsSafeFilesystem extends Filesystem
{
    /**
     * Replace files safely when concurrent Blade compilation occurs on Windows.
     *
     * Windows cannot always rename a temporary file over an existing compiled
     * view. This is especially visible when two web workers compile the same
     * Blade template at the same time. Linux keeps Laravel's native atomic
     * implementation; Windows receives a race-safe fallback.
     */
    public function replace($path, $content, $mode = null)
    {
        if (DIRECTORY_SEPARATOR !== '\\') {
            parent::replace($path, $content, $mode);

            return;
        }

        clearstatcache(true, $path);

        $path = realpath($path) ?: $path;
        $directory = dirname($path);
        $tempPath = tempnam($directory, basename($path));

        if ($tempPath === false) {
            throw new RuntimeException("Unable to create a temporary file in [{$directory}].");
        }

        try {
            @chmod($tempPath, $mode ?? (0777 - umask()));

            if (file_put_contents($tempPath, $content) === false) {
                throw new RuntimeException("Unable to write temporary file [{$tempPath}].");
            }

            if (@rename($tempPath, $path)) {
                $tempPath = null;

                return;
            }

            clearstatcache(true, $path);

            // Another worker may have completed the exact same compilation.
            // In that case the desired state is already present.
            if (is_file($path) && hash_equals(hash_file('sha256', $path), hash_file('sha256', $tempPath))) {
                return;
            }

            // Windows cannot rename over an existing file. Remove the stale
            // target first and preserve the temporary file as the replacement.
            if ((!file_exists($path) || @unlink($path)) && @rename($tempPath, $path)) {
                $tempPath = null;

                return;
            }

            // Last resort for a target held open by a local PHP/OPcache worker.
            // LOCK_EX prevents readers from observing a partially written view.
            if (file_put_contents($path, $content, LOCK_EX) === false) {
                throw new RuntimeException("Unable to replace file [{$path}].");
            }
        } finally {
            if (is_string($tempPath) && is_file($tempPath)) {
                @unlink($tempPath);
            }
        }
    }
}
