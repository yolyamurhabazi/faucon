<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Http\Controllers\Web\Concerns\UsesSingleCatalogSearch;
use App\Models\Webinar;
use Illuminate\Http\Request;

class RewardCoursesController extends Controller
{
    use UsesSingleCatalogSearch;

    public function index(Request $request)
    {
        $this->prepareSingleCatalogSearch($request);
        $webinarsQuery = Webinar::where('webinars.status', 'active')
            ->where('private', false)
            ->whereNotNull('points');

        $classesController = new ClassesController();


        $webinarsQuery = $classesController->handleFilters($request, $webinarsQuery);

        $getListData = $classesController->getListData($request, $webinarsQuery);

        if ($request->ajax()) {
            return $getListData;
        }

        $seoSettings = getSeoMetas('reward_courses');
        $pageTitle = !empty($seoSettings['title']) ? $seoSettings['title'] : '';
        $pageDescription = !empty($seoSettings['description']) ? $seoSettings['description'] : '';
        $pageRobot = getPageRobot('reward_courses');

        $data = [
            'pageTitle' => $pageTitle,
            'pageDescription' => $pageDescription,
            'pageRobot' => $pageRobot,
            'pageBasePath' => $request->getPathInfo(),
        ];
        $data = array_merge($data, $getListData);

        return view('design_1.web.courses.lists.reward_courses', $data);
    }
}
