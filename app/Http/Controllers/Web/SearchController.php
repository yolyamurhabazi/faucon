<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Models\Blog;
use App\Models\Bundle;
use App\Models\Job;
use App\Models\Product;
use App\Models\ResearchRecord;
use App\Models\Role;
use App\Models\UpcomingCourse;
use App\Models\Webinar;
use App\User;
use App\Services\Professional\ProfessionalAccessService;
use App\Services\Professional\ProfessionalFeedService;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Http\Request;

class SearchController extends Controller
{
    public function index(Request $request)
    {
        $seoSettings = getSeoMetas('search');
        $pageTitle = !empty($seoSettings['title']) ? $seoSettings['title'] : trans('site.search_page_title');
        $pageDescription = !empty($seoSettings['description']) ? $seoSettings['description'] : trans('site.search_page_title');
        $pageRobot = getPageRobot('search');

        $data = [
            'pageTitle' => $pageTitle,
            'pageDescription' => $pageDescription,
            'pageRobot' => $pageRobot,
            'resultCount' => 0,
        ];

        $search = $request->get('search', null);

        if (!empty($search) and strlen($search) >= 3) {
            $searchData = $this->getSearchData($search);
            $data = array_merge($data, $searchData);
        }

        return view('design_1.web.search.index', $data);
    }

    private function getSearchData($search)
    {
        // Hashtag links use the global search page. The marker is presentation,
        // not part of the stored label, so all existing catalogues also receive
        // the useful normalized term.
        $search = trim(ltrim((string) $search, '#'));

        $webinarsQuery = Webinar::query()->where('status', 'active')
            ->where('private', false)
            ->where('only_for_students', false)
            ->where(function (Builder $query) use ($search) {
                $query->whereTranslationLike('title', "%$search%");
                $query->orWhereTranslationLike('description', "%$search%");
            })
            ->with([
                'teacher' => function ($query) {
                    $query->select('id', 'full_name', 'username', 'bio', 'role_id', 'role_name', 'avatar', 'avatar_settings');
                },
                'reviews'
            ]);

        $webinarsCount = deepClone($webinarsQuery)->count();
        $webinars = $webinarsQuery
            ->inRandomOrder()
            ->limit(20)
            ->get();

        $bundlesQuery = Bundle::query()->where('status', 'active')
            ->where('private', false)
            ->where('only_for_students', false)
            ->where(function (Builder $query) use ($search) {
                $query->whereTranslationLike('title', "%$search%");
                $query->orWhereTranslationLike('description', "%$search%");
            })
            ->with([
                'teacher' => function ($query) {
                    $query->select('id', 'full_name', 'username', 'bio', 'role_id', 'role_name', 'avatar', 'avatar_settings');
                },
                'reviews'
            ]);

        $bundlesCount = deepClone($bundlesQuery)->count();
        $bundles = $bundlesQuery
            ->inRandomOrder()
            ->limit(20)
            ->get();

        $upcomingCoursesQuery = UpcomingCourse::query()->where('status', 'active')
            ->where(function (Builder $query) use ($search) {
                $query->whereTranslationLike('title', "%$search%");
                $query->orWhereTranslationLike('description', "%$search%");
            })
            ->with([
                'teacher' => function ($query) {
                    $query->select('id', 'full_name', 'username', 'bio', 'role_id', 'role_name', 'avatar', 'avatar_settings');
                },
            ]);

        $upcomingCoursesCount = deepClone($upcomingCoursesQuery)->count();
        $upcomingCourses = $upcomingCoursesQuery
            ->inRandomOrder()
            ->limit(20)
            ->get();

        $productsQuery = Product::query()->where('status', 'active')
            ->where(function (Builder $query) use ($search) {
                $query->whereTranslationLike('title', "%$search%");
                $query->orWhereTranslationLike('summary', "%$search%");
                $query->orWhereTranslationLike('description', "%$search%");
            })
            ->with([
                'creator' => function ($query) {
                    $query->select('id', 'full_name', 'username', 'bio', 'role_id', 'role_name', 'avatar', 'avatar_settings');
                }
            ]);

        $productsCount = deepClone($productsQuery)->count();
        $products = $productsQuery
            ->inRandomOrder()
            ->limit(20)
            ->get();

        $postsQuery = Blog::query()->where('status', 'publish')
            ->where(function (Builder $query) use ($search) {
                $query->whereTranslationLike('title', "%$search%");
                $query->orWhereTranslationLike('description', "%$search%");
                $query->orWhereTranslationLike('content', "%$search%");
            })
            ->with([
                'author' => function ($query) {
                    $query->select('id', 'full_name', 'username', 'bio', 'role_id', 'role_name', 'avatar', 'avatar_settings');
                }
            ]);

        $postsCount = deepClone($postsQuery)->count();
        $posts = $postsQuery
            ->inRandomOrder()
            ->limit(20)
            ->get();

        $usersQuery = User::query()->where('status', 'active')
            ->where(function (Builder $query) use ($search) {
                $query->where('full_name', 'like', "%$search%");
                $query->orWhere('email', 'like', "%$search%");
                $query->orWhere('mobile', 'like', "%$search%");
            })
            ->where(function (Builder $query) {
                $query->where('role_name', Role::$teacher);
                $query->orWhere('role_name', Role::$organization);
            });

        $usersCount = deepClone($usersQuery)->count();

        $instructors = deepClone($usersQuery)->where('role_name', Role::$teacher)
            ->inRandomOrder()
            ->limit(20)
            ->get();

        $organizations = deepClone($usersQuery)->where('role_name', Role::$organization)
            ->inRandomOrder()
            ->limit(20)
            ->get();

        $jobs = Job::query()->where('status', 'publish')
            ->where(function (Builder $query) use ($search) {
                $query->whereTranslationLike('title', "%$search%");
                $query->orWhereTranslationLike('summary', "%$search%");
                $query->orWhereTranslationLike('description', "%$search%");
            })
            ->with([
                'creator' => function ($query) {
                    $query->select('id', 'full_name', 'avatar', 'avatar_settings');
                }
            ])
            ->inRandomOrder()
            ->limit(20)
            ->get();

        $jobsCount = $jobs->count();
        $publications = collect();
        $publicationsCount = 0;
        if (!empty(getFeaturesSettings('research_repository'))) {
            $publicationsQuery = ResearchRecord::query()->publicCatalog()
                ->where(function (Builder $query) use ($search) {
                    $query->whereHas('translations', fn ($translations) => $translations->where('title', 'like', "%$search%")
                        ->orWhere('abstract', 'like', "%$search%")->orWhere('description', 'like', "%$search%"))
                        ->orWhereHas('keywords', fn ($keywords) => $keywords->where('keyword', 'like', "%$search%"))
                        ->orWhereHas('contributors', fn ($contributors) => $contributors->where('display_name', 'like', "%$search%"));
                })->with(['translations', 'contributors', 'subjects.translations'])
                ->withCount([
                    'metricEvents as views_count' => fn ($q) => $q->where('event_type', 'view'),
                    'metricEvents as downloads_count' => fn ($q) => $q->where('event_type', 'download'),
                ]);
            if ($viewerId = auth('web')->id()) {
                $publicationsQuery = app(ProfessionalAccessService::class)->excludeBlockedAuthors($publicationsQuery, 'owner_id', (int) $viewerId);
            }
            $publicationsCount = (clone $publicationsQuery)->count();
            $publications = $publicationsQuery->latest('published_at')->limit(12)->get();
        }

        $socialPosts = collect();
        $socialPostsCount = 0;
        if (!empty(getFeaturesSettings('professional_network')) && !empty(getFeaturesSettings('social_feed_v2'))) {
            $socialPostsQuery = app(ProfessionalFeedService::class)
                ->query(auth('web')->user(), 'latest')
                ->where(function (Builder $query) use ($search) {
                    $query->where('professional_posts.body', 'like', "%{$search}%")
                        ->orWhereHas('hashtags', function (Builder $hashtags) use ($search) {
                            $hashtags->where('label', 'like', "%{$search}%")
                                ->orWhere('slug', 'like', "%{$search}%");
                        })
                        ->orWhereHas('skills.translations', fn (Builder $translations) => $translations->where('title', 'like', "%{$search}%"));
                });

            $socialPostsCount = (clone $socialPostsQuery)->count('professional_posts.id');
            $socialPosts = $socialPostsQuery->limit(12)->get();
        }

        return [
            'resultCount' => $webinarsCount + $bundlesCount + $upcomingCoursesCount + $productsCount + $postsCount + $usersCount + $jobsCount + $publicationsCount + $socialPostsCount,
            'webinars' => $webinars,
            'bundles' => $bundles,
            'products' => $products,
            'upcomingCourses' => $upcomingCourses,
            'posts' => $posts,
            'instructors' => $instructors,
            'organizations' => $organizations,
            'jobs' => $jobs,
            'publications' => $publications,
            'socialPosts' => $socialPosts,
        ];
    }
}
