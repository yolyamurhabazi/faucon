<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Http\Controllers\Web\Concerns\UsesSingleCatalogSearch;
use App\Models\Bundle;
use App\Models\SpecialOffer;
use App\Models\Ticket;
use App\Models\Webinar;
use App\Models\WebinarFilterOption;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;

class ClassesController extends Controller
{
    use UsesSingleCatalogSearch;

    public $tableName = 'webinars';
    public $columnId = 'webinar_id';


    public function index(Request $request)
    {
        $this->prepareSingleCatalogSearch($request);
        $webinarsQuery = Webinar::where('webinars.status', 'active');

        $webinarsQuery->where('private', false); // Ignore Private (Courses||Bundles)
        $webinarsQuery->where('only_for_students', false); // Ignore Available Only for Students

        $webinarsQuery = $this->handleFilters($request, $webinarsQuery);

        $getListData = $this->getListData($request, $webinarsQuery);

        if ($request->ajax()) {
            return $getListData;
        }


        $seoSettings = getSeoMetas('classes');
        $pageTitle = $seoSettings['title'] ?? '';
        $pageDescription = $seoSettings['description'] ?? '';
        $pageRobot = getPageRobot('classes');

        $data = [
            'pageTitle' => $pageTitle,
            'pageDescription' => $pageDescription,
            'pageRobot' => $pageRobot,
            'pageBasePath' => $request->getPathInfo(),
        ];
        $data = array_merge($data, $getListData);

        return view('design_1.web.courses.lists.classes', $data);
    }

    public function handleFilters($request, $query)
    {
        $query->whereHas('teacher', function ($query) {
            $query->where('status', 'active')
                ->where(function ($query) {
                    $query->where('ban', false)
                        ->orWhere(function ($query) {
                            $query->whereNotNull('ban_end_at')
                                ->where('ban_end_at', '<', time());
                        });
                });
        });
        $search = trim((string) $request->get('search', ''));
        if ($search !== '') {
            $like = $this->catalogSearchPattern($search);
            $query->where(function ($catalog) use ($like) {
                $catalog->whereHas('translations', fn ($translations) => $translations
                    ->where('title', 'like', $like)->orWhere('summary', 'like', $like)
                    ->orWhere('description', 'like', $like)->orWhere('seo_description', 'like', $like))
                    ->orWhereHas('teacher', fn ($teacher) => $teacher->where('full_name', 'like', $like)->orWhere('bio', 'like', $like)->orWhere('about', 'like', $like))
                    ->orWhereHas('creator', fn ($creator) => $creator->where('full_name', 'like', $like)->orWhere('bio', 'like', $like)->orWhere('about', 'like', $like))
                    ->orWhereHas('category.translations', fn ($translations) => $translations->where('title', 'like', $like)->orWhere('subtitle', 'like', $like))
                    ->orWhereHas('tags', fn ($tags) => $tags->where('title', 'like', $like))
                    ->orWhereHas('professionalSkills.translations', fn ($skills) => $skills->where('title', 'like', $like)->orWhere('description', 'like', $like))
                    ->orWhereHas('chapters.translations', fn ($chapters) => $chapters->where('title', 'like', $like))
                    ->orWhereHas('textLessons.translations', fn ($lessons) => $lessons->where('title', 'like', $like)->orWhere('summary', 'like', $like)->orWhere('content', 'like', $like));
            });
        }

        return $query->orderByDesc("{$this->tableName}.created_at")->orderByDesc("{$this->tableName}.id");
    }

    public function getListData(Request $request, $query)
    {
        $page = $request->get('page') ?? 1;
        $count = 9;

        $cloneQuery = deepClone($query);
        $total = DB::table(DB::raw("({$cloneQuery->toSql()}) as sub"))
            ->mergeBindings($cloneQuery->getQuery()) // bind parameters
            ->count();

        $query->limit($count);
        $query->offset(($page - 1) * $count);

        $courses = $query->get();

        if ($request->ajax()) {
            return $this->getAjaxResponse($request, $courses, $total, $count);
        }

        return [
            'courses' => $courses,
            'total' => $total,
            'pagination' => $this->makePagination($request, $courses, $total, $count, true),
        ];
    }

    public function getAjaxResponse(Request $request, $courses, $total, $count)
    {
        $html = "";

        if ($request->get('card') == "list") {
            $html = (string)view()->make('design_1.web.courses.components.cards.rows.index', [
                'courses' => $courses,
                'rowCardClassName' => "col-12 mt-24",
                //'withoutStyles' => true
            ]);
        } else {
            $html = (string)view()->make('design_1.web.courses.components.cards.grids.index', [
                'courses' => $courses,
                'gridCardClassName' => "col-12 col-md-6 col-lg-4 mt-24",
                'withoutStyles' => true
            ]);
        }

        return response()->json([
            'data' => $html,
            'pagination' => $this->makePagination($request, $courses, $total, $count, true)
        ]);
    }

    public function getCoursesCountByRatings($query)
    {
        $ratings = [];

        $query2 = $query->join('webinar_reviews', function ($join) {
            $join->on("{$this->tableName}.id", '=', "webinar_reviews.{$this->columnId}");
            $join->where('webinar_reviews.status', 'active');
        })
            ->whereNotNull('rates')
            ->select("{$this->tableName}.*", DB::raw('avg(rates) as rates'))
            ->groupBy("{$this->tableName}.id");


        foreach ([5, 4, 3, 2, 1] as $rateNum) {
            $first = ($rateNum == 1) ? 0 : $rateNum;
            $next = $rateNum + 1;

            $ratings[$rateNum] = deepClone($query2)
                ->where('rates', '>=', $first)
                ->where('rates', '<', $next)
                ->get()->count();
        }

        return $ratings;
    }
}
