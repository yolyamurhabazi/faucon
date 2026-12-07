<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Http\Controllers\Web\Concerns\UsesSingleCatalogSearch;
use App\Models\Bundle;
use App\Models\Category;
use App\Models\FeatureWebinar;
use App\Models\Sale;
use App\Models\Ticket;
use App\Models\Translation\CategoryTranslation;
use App\Models\Webinar;
use App\Models\WebinarFilterOption;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;

class CategoriesController extends Controller
{
    use UsesSingleCatalogSearch;

    public function index(Request $request, $categorySlug, $subCategorySlug = null)
    {
        $this->prepareSingleCatalogSearch($request);
        if (!empty($categorySlug)) {
            $categoryQuery = Category::query()->where('slug', $categorySlug);

            if (!empty($subCategorySlug)) {
                $categoryQuery = Category::query()->where('slug', $subCategorySlug);
            }

            $categoryQuery->where('enable', true);

            $category = $categoryQuery->withCount('webinars')->first();

            if (!empty($category)) {
                $categoryIds = [$category->id];

                if (!empty($category->subCategories) and count($category->subCategories)) {
                    $categoryIds = array_merge($categoryIds, $category->subCategories->pluck('id')->toArray());
                }

                $featureWebinars = FeatureWebinar::whereIn('page', ['categories', 'home_categories'])
                    ->where('status', 'publish')
                    ->whereHas('webinar', function ($q) use ($categoryIds) {
                        $q->where('status', Webinar::$active);
                        $q->whereHas('category', function ($q) use ($categoryIds) {
                            $q->whereIn('id', $categoryIds);
                        });
                    })
                    ->with([
                        'webinar' => function ($query) {
                            $query->with([
                                'teacher' => function ($qu) {
                                    $qu->select('id', 'username', 'full_name', 'role_id', 'role_name', 'avatar', 'avatar_settings');
                                }
                            ]);
                        }])
                    ->orderBy('updated_at', 'desc')
                    ->get();


                $webinarsQuery = Webinar::where('webinars.status', 'active')
                    ->whereIn('category_id', $categoryIds);

                $classesController = new ClassesController();
                $webinarsQuery->where('private', false); // Ignore Private (Courses||Bundles)
                $webinarsQuery->where('only_for_students', false); // Ignore Available Only for Students

                $webinarsQuery = $classesController->handleFilters($request, $webinarsQuery);

                $getListData = $classesController->getListData($request, $webinarsQuery);

                if ($request->ajax()) {
                    return $getListData;
                }

                $seoSettings = getSeoMetas('categories');
                $pageTitle = !empty($seoSettings['title']) ? $seoSettings['title'] : trans('site.categories_page_title');
                $pageDescription = !empty($seoSettings['description']) ? $seoSettings['description'] : trans('site.categories_page_title');
                $pageRobot = getPageRobot('categories');

                $data = [
                    'pageTitle' => $pageTitle,
                    'pageDescription' => $pageDescription,
                    'pageRobot' => $pageRobot,
                    'category' => $category,
                    'featureWebinars' => $featureWebinars,
                    'pageBasePath' => $request->getPathInfo(),
                ];

                $data = array_merge($data, $getListData);

                return view('design_1.web.courses.lists.with_category', $data);
            }
        }

        abort(404);
    }

}
