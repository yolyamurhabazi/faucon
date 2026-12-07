<?php

namespace App\Services\Discovery;

use Illuminate\Http\Request;

class PublicDiscoveryShellService
{
    public const FRAGMENT_HEADER = 'X-LMS-Shell';

    public function enabled(Request $request): bool
    {
        return !empty(getFeaturesSettings('public_discovery_shell')) && $this->isEligible($request);
    }

    public function isEligible(Request $request): bool
    {
        if (!$request->isMethod('GET')) {
            return false;
        }

        $path = trim($request->path(), '/');

        if ($path === '') {
            return true;
        }

        $excluded = [
            '#^(login|logout|register|verification|forget-password|reset-password)(/|$)#',
            '#^(panel|admin|cart|payments|subscribes|installments|gift|forms|contact)(/|$)#',
            '#^course/[^/]+/(learning|chat-room|file|lessons|free|installments|points|waitlists)(/|$)#',
            '#^(research/.+/(cite\.|files/)|oai/|qr/)#',
            '#^portfolio/[^/]+/(print|pdf)$#',
            '#^jobs/[^/]+/apply(/|$)#',
            '#^products/[^/]+/(files|installments)(/|$)#',
            '#^events/validation(/|$)#',
            '#^forums/create-topic$#',
        ];

        foreach ($excluded as $pattern) {
            if (preg_match($pattern, $path)) {
                return false;
            }
        }

        $eligible = [
            '#^(search|classes|reward-courses)(/|$)#',
            '#^course/[^/]+$#',
            '#^(instructors|organizations)(/|$)#',
            '#^users/[^/]+/profile$#',
            '#^(blog|forums|jobs|research|ecosystem|startups|projects|freelancers|portfolios)(/|$)#',
            '#^network/posts/[^/]+$#',
            '#^portfolio/[^/]+$#',
            '#^(products|reward-products|bundles|events|upcoming_courses|meeting-packages)(/|$)#',
            '#^(categories|tags)(/|$)#',
        ];

        foreach ($eligible as $pattern) {
            if (preg_match($pattern, $path)) {
                return true;
            }
        }

        return false;
    }

    public function isFragment(Request $request): bool
    {
        return $request->header(self::FRAGMENT_HEADER) === 'fragment';
    }

    public function module(Request $request): string
    {
        $segment = $request->segment(1);

        return match ($segment) {
            null => 'home',
            'classes', 'course', 'bundles', 'reward-courses' => 'courses',
            'instructors', 'organizations', 'users' => 'people',
            'research' => 'research',
            'jobs', 'ecosystem', 'startups', 'projects', 'freelancers', 'portfolios', 'portfolio' => 'ecosystem',
            'blog', 'forums' => 'community',
            'products', 'reward-products' => 'store',
            'events', 'upcoming_courses', 'meeting-packages' => 'explore',
            'search', 'categories', 'tags' => 'search',
            'network' => 'home',
            default => 'home',
        };
    }

    public function context(Request $request): array
    {
        $module = $this->module($request);

        return [
            'enabled' => $this->enabled($request),
            'module' => $module,
            'menuGroups' => $this->menuGroups(),
            'topItems' => $this->topItems(),
            'mobileItems' => $this->mobileItems(),
            'search' => $this->searchContext($request),
        ];
    }

    public function searchContext(Request $request): array
    {
        $segment = $request->segment(1);
        $module = $this->module($request);

        $action = match ($segment) {
            null => '/',
            'classes', 'course', 'reward-courses' => '/classes',
            'bundles' => '/bundles',
            'instructors', 'users' => '/instructors',
            'organizations' => '/organizations',
            'research' => '/research',
            'jobs' => '/jobs',
            'startups' => '/startups',
            'projects' => '/projects',
            'freelancers' => '/freelancers',
            'portfolios', 'portfolio' => '/portfolios',
            'blog' => '/blog',
            'forums' => '/forums',
            'products' => '/products',
            'reward-products' => '/reward-products',
            'events' => '/events',
            'upcoming_courses' => '/upcoming_courses',
            'meeting-packages' => '/meeting-packages',
            default => '/search',
        };

        $placeholder = match ($segment) {
            null => trans('discovery.search_publications'),
            'jobs' => trans('discovery.search_jobs'),
            'startups' => trans('discovery.search_startups'),
            'projects' => trans('discovery.search_projects'),
            'freelancers' => trans('discovery.search_freelancers'),
            'portfolios', 'portfolio' => trans('discovery.search_portfolios'),
            'blog' => trans('discovery.search_blog'),
            'forums' => trans('discovery.search_forums'),
            'products', 'reward-products' => trans('discovery.search_store'),
            'events', 'upcoming_courses', 'meeting-packages' => trans('discovery.search_events'),
            default => match ($module) {
                'courses' => trans('discovery.search_courses'),
                'people' => trans('discovery.search_people'),
                'research' => trans('discovery.search_research'),
                default => trans('discovery.search_placeholder'),
            },
        };

        return [
            'action' => $action,
            'placeholder' => $placeholder,
            'label' => $placeholder,
            'value' => trim((string) $request->query('search', '')),
        ];
    }

    public function menuGroups(): array
    {
        return array_values(array_filter([
            [
                'title' => trans('discovery.learn'),
                'items' => [
                    $this->item('home', trans('discovery.home'), '/', 'home-2'),
                    $this->item('courses', trans('discovery.courses'), '/classes', 'book-1'),
                    $this->item('people', trans('discovery.instructors'), '/instructors', 'teacher'),
                ],
            ],
            [
                'title' => trans('discovery.career'),
                'items' => array_values(array_filter([
                    !empty(getJobsGeneralSettings('status')) ? $this->item('ecosystem', trans('discovery.jobs'), '/jobs', 'briefcase') : null,
                    !empty(getFeaturesSettings('startup_ecosystem')) ? $this->item('ecosystem', trans('discovery.startups'), '/startups', 'building-4') : null,
                    !empty(getFeaturesSettings('professional_projects')) ? $this->item('ecosystem', trans('discovery.projects'), '/projects', 'folder-open') : null,
                    !empty(getFeaturesSettings('freelance_marketplace')) ? $this->item('ecosystem', trans('discovery.freelancers'), '/freelancers', 'people') : null,
                    !empty(getFeaturesSettings('professional_portfolio')) ? $this->item('ecosystem', trans('discovery.portfolios'), '/portfolios', 'profile-2user') : null,
                ])),
            ],
            [
                'title' => trans('discovery.knowledge'),
                'items' => array_values(array_filter([
                    !empty(getFeaturesSettings('research_repository')) ? $this->item('research', trans('discovery.research'), '/research', 'archive-book') : null,
                    $this->item('community', trans('discovery.blog'), '/blog', 'note-2'),
                    $this->item('community', trans('discovery.forums'), '/forums', 'messages'),
                ])),
            ],
            [
                'title' => trans('discovery.explore'),
                'items' => [
                    $this->item('explore', trans('discovery.events'), '/events', 'calendar'),
                    $this->item('store', trans('discovery.store'), '/products', 'shopping-bag'),
                    $this->item('explore', trans('discovery.upcoming_courses'), '/upcoming_courses', 'calendar-tick'),
                ],
            ],
        ], fn (array $group) => !empty($group['items'])));
    }

    public function topItems(): array
    {
        return array_values(array_filter([
            $this->item('home', trans('discovery.home'), '/', 'home-2'),
            $this->item('courses', trans('discovery.courses'), '/classes', 'book-1'),
            !empty(getFeaturesSettings('research_repository')) ? $this->item('research', trans('discovery.research'), '/research', 'archive-book') : null,
            $this->item('ecosystem', trans('discovery.ecosystem'), '/ecosystem', 'category-2'),
            $this->item('community', trans('discovery.community'), '/forums', 'messages'),
        ]));
    }

    public function mobileItems(): array
    {
        return array_values(array_filter([
            $this->item('home', trans('discovery.home'), '/', 'home-2'),
            $this->item('courses', trans('discovery.courses'), '/classes', 'book-1'),
            !empty(getFeaturesSettings('research_repository')) ? $this->item('research', trans('discovery.research'), '/research', 'archive-book') : null,
            $this->item('ecosystem', trans('discovery.ecosystem'), '/ecosystem', 'category-2'),
            $this->item('account', trans('discovery.account'), auth()->check() ? '/panel' : '/login', 'profile-circle', true),
        ]));
    }

    private function item(string $module, string $title, string $url, string $icon, bool $noShell = false): array
    {
        return compact('module', 'title', 'url', 'icon', 'noShell');
    }
}
