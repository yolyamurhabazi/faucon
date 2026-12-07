<?php

namespace App\Http\Middleware;

use App\Services\Discovery\PublicDiscoveryShellService;
use Closure;
use Illuminate\Http\Request;
use Illuminate\Http\Response;
use Symfony\Component\HttpFoundation\BinaryFileResponse;
use Symfony\Component\HttpFoundation\RedirectResponse;

class PublicDiscoveryShellFragment
{
    public function __construct(private PublicDiscoveryShellService $shell)
    {
    }

    public function handle(Request $request, Closure $next)
    {
        $response = $next($request);

        if (!$this->shell->enabled($request) || !$this->shell->isFragment($request) ||
            $response instanceof RedirectResponse || $response instanceof BinaryFileResponse ||
            !method_exists($response, 'getContent') || !$response->isSuccessful()) {
            return $response;
        }

        $html = (string) $response->getContent();
        $center = $this->between($html, '<!-- PUBLIC_SHELL_CENTER_START -->', '<!-- PUBLIC_SHELL_CENTER_END -->');
        $right = $this->between($html, '<!-- PUBLIC_SHELL_RIGHT_START -->', '<!-- PUBLIC_SHELL_RIGHT_END -->');

        if ($center === null) {
            return $response;
        }

        $title = $this->headValue($html, '#<title[^>]*>(.*?)</title>#is');
        $description = $this->metaContent($html, 'description');
        $canonical = $this->canonical($html) ?: $request->fullUrl();

        $fragment = response()->json([
            'success' => true,
            'data' => [
                'url' => $request->fullUrl(),
                'title' => $title,
                'module' => $this->shell->module($request),
                'canonical' => $canonical,
            ],
            'html' => ['center' => $center, 'right_rail' => $right ?? ''],
            'meta' => [
                'description' => $description,
                'active_nav' => $this->shell->module($request),
                'scroll_key' => hash('sha256', $request->fullUrl()),
                'search' => $this->shell->searchContext($request),
                'assets' => $this->assets($html),
            ],
            'message' => null,
        ]);

        $fragment->headers->set('Cache-Control', auth()->check() ? 'private, no-store' : 'public, max-age=60');
        $fragment->headers->set('Vary', 'X-LMS-Shell, Accept-Language, Cookie');

        return $fragment;
    }

    private function between(string $html, string $start, string $end): ?string
    {
        $startAt = strpos($html, $start);
        if ($startAt === false) return null;
        $startAt += strlen($start);
        $endAt = strpos($html, $end, $startAt);
        return $endAt === false ? null : trim(substr($html, $startAt, $endAt - $startAt));
    }

    private function headValue(string $html, string $pattern): string
    {
        return preg_match($pattern, $html, $matches) ? trim(html_entity_decode(strip_tags($matches[1]), ENT_QUOTES, 'UTF-8')) : '';
    }

    private function metaContent(string $html, string $name): string
    {
        $pattern = '#<meta[^>]+name=["\']'.preg_quote($name, '#').'["\'][^>]+content=["\'](.*?)["\'][^>]*>#is';
        return preg_match($pattern, $html, $matches) ? html_entity_decode($matches[1], ENT_QUOTES, 'UTF-8') : '';
    }

    private function canonical(string $html): string
    {
        $pattern = '#<link[^>]+rel=["\']canonical["\'][^>]+href=["\'](.*?)["\'][^>]*>#is';
        return preg_match($pattern, $html, $matches) ? html_entity_decode($matches[1], ENT_QUOTES, 'UTF-8') : '';
    }

    private function assets(string $html): array
    {
        $assets = ['styles' => [], 'scripts' => []];
        preg_match_all('#<(?:link|script)\b[^>]*>#i', $html, $tags);

        foreach ($tags[0] as $tag) {
            if (
                stripos($tag, '<link') === 0
                && preg_match('#\brel=["\'][^"\']*\bstylesheet\b[^"\']*["\']#i', $tag)
                && preg_match('#href=["\']([^"\']+)["\']#i', $tag, $match)
                && $this->allowedAsset($match[1], 'style')
            ) {
                $assets['styles'][] = $match[1];
            } elseif (
                stripos($tag, '<script') === 0
                && preg_match('#src=["\']([^"\']+)["\']#i', $tag, $match)
                && $this->allowedAsset($match[1], 'script')
            ) {
                $assets['scripts'][] = $match[1];
            }
        }

        $assets['styles'] = array_values(array_unique($assets['styles']));
        $assets['scripts'] = array_values(array_unique($assets['scripts']));
        return $assets;
    }

    private function allowedAsset(string $url, string $kind): bool
    {
        $path = parse_url(html_entity_decode($url, ENT_QUOTES, 'UTF-8'), PHP_URL_PATH);
        if (!is_string($path)) return false;

        if (str_starts_with($path, '/build/assets/')) return true;

        return $kind === 'style'
            ? str_starts_with($path, '/assets/design_1/css/')
            : str_starts_with($path, '/assets/design_1/js/');
    }
}
