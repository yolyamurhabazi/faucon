<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Services\Discovery\PublicDiscoveryHomeService;
use App\Services\Professional\SocialHomeFeedService;
use App\Services\Professional\ReactSocialFeedService;
use App\Support\ReactModules;
use Illuminate\Http\Request;

class HomeController extends Controller
{
    public function index(Request $request, PublicDiscoveryHomeService $discovery, SocialHomeFeedService $socialFeed, ReactSocialFeedService $reactFeed)
    {
        $activeTheme = getActiveTheme();
        $homeLanding = $activeTheme->homeLanding;

        $seoSettings = getSeoMetas('home');
        $pageTitle = !empty($seoSettings['title']) ? $seoSettings['title'] : trans('home.home_title');
        $pageDescription = !empty($seoSettings['description']) ? $seoSettings['description'] : trans('home.home_title');
        $pageRobot = getPageRobot('home');

        $data = [
            'pageTitle' => $pageTitle,
            'pageDescription' => $pageDescription,
            'pageRobot' => $pageRobot,
            'activeTheme' => $activeTheme,
            'homeLanding' => $homeLanding,
        ];

        if (!empty(getFeaturesSettings('public_discovery_shell'))) {
            $socialEnabled = !empty(getFeaturesSettings('professional_network'))
                && !empty(getFeaturesSettings('social_feed_v2'));

            if ($socialEnabled) {
                if ($request->query('tab') === 'drafts' && !auth('web')->check()) {
                    return redirect('/login?redirect=' . urlencode('/?tab=drafts'));
                }

                $reactEnabled = ReactModules::enabled('react_home_feed') && $request->query('react') !== '0';
                if ($reactEnabled) {
                    $data['reactHomeData'] = $reactFeed->data($request);
                } else {
                    $data = array_merge($data, $socialFeed->data($request));
                }
                $data['reactHomeEnabled'] = $reactEnabled;
                $data['socialHomeEnabled'] = true;
            } else {
                $data['discoverySections'] = $discovery->sections(auth()->user());
                $data['socialHomeEnabled'] = false;
            }

            return view('design_1.web.discovery.home', $data);
        }

        return view('design_1.web.home.index', $data);
    }
}
