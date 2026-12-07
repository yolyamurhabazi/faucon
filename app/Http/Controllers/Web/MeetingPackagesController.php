<?php

namespace App\Http\Controllers\Web;


use App\Bitwise\UserLevelOfTraining;
use App\Http\Controllers\Controller;
use App\Http\Controllers\Web\Concerns\UsesSingleCatalogSearch;
use App\Mixins\MeetingPackages\MeetingPackageSoldMixins;
use App\Models\MeetingPackage;
use App\Models\Order;
use App\Models\OrderItem;
use App\Models\Sale;
use App\Models\UserMeta;
use App\Models\UserOccupation;
use App\User;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Http\Request;

class MeetingPackagesController extends Controller
{
    use UsesSingleCatalogSearch;

    public function __construct()
    {
        if (empty(getMeetingPackagesSettings("status"))) {
            abort(403);
        }
    }

    public function index(Request $request)
    {
        $this->prepareSingleCatalogSearch($request);
        $query = MeetingPackage::query()->where('enable', true);
        $query->whereHas('creator', function (Builder $query) {
            $query->whereDoesntHave('meeting');

            $query->orWhereHas('meeting', function (Builder $query) {
                $query->where('enable_meeting_packages', true);
            });
        });

        $query = $this->handleFilters($request, $query);
        $getListData = $this->getListData($request, $query);

        if ($request->ajax()) {
            return $getListData;
        }

        $seoSettings = getSeoMetas('meeting_packages_lists');
        $pageTitle = $seoSettings['title'] ?? trans('update.meeting_packages');
        $pageDescription = $seoSettings['description'] ?? '';
        $pageRobot = getPageRobot('meeting_packages_lists');

        $data = [
            'pageTitle' => $pageTitle,
            'pageDescription' => $pageDescription,
            'pageRobot' => $pageRobot,
            'seoSettings' => $seoSettings,
            'pageBasePath' => "/meeting-packages",
        ];

        $data = array_merge($data, $getListData);

        return view('design_1.web.meeting_packages.lists.index', $data);
    }

    private function handleFilters(Request $request, Builder $query): Builder
    {
        $search = trim((string) $request->get('search', ''));
        if ($search !== '') {
            $like = $this->catalogSearchPattern($search);
            $query->where(function ($catalog) use ($like) {
                $catalog->whereHas('translations', fn ($translations) => $translations->where('title', 'like', $like))
                    ->orWhereHas('creator', fn ($creator) => $creator->where('full_name', 'like', $like)
                        ->orWhere('username', 'like', $like)->orWhere('bio', 'like', $like)->orWhere('about', 'like', $like));
            });
        }

        return $query->orderByDesc('meeting_packages.created_at')->orderByDesc('meeting_packages.id');
    }

    private function getListData(Request $request, $query)
    {
        $page = $request->get('page') ?? 1;
        $count = 9;

        $total = $query->get()->count();

        $query->limit($count);
        $query->offset(($page - 1) * $count);

        $meetingPackages = $query->with([
            'creator' => function ($query) {
                $query->select('id', 'full_name', 'role_name', 'role_id', 'username', 'avatar', 'avatar_settings', 'bio', 'about', 'verified', 'cover_img', 'profile_secondary_image');
            }
        ])->get();

        if ($request->ajax()) {
            return $this->getAjaxResponse($request, $meetingPackages, $total, $count);
        }

        return [
            'meetingPackages' => $meetingPackages,
            'total' => $total,
            'pagination' => $this->makePagination($request, $meetingPackages, $total, $count, true),
        ];
    }

    private function getAjaxResponse(Request $request, $meetingPackages, $total, $count)
    {
        $html = (string)view()->make('design_1.web.meeting_packages.components.cards.grids.index', [
            'meetingPackages' => $meetingPackages,
            'gridCardClassName' => "col-12 col-md-6 col-lg-4 mt-24",
            'withoutStyles' => true
        ]);

        return response()->json([
            'data' => $html,
            'pagination' => $this->makePagination($request, $meetingPackages, $total, $count, true)
        ]);
    }

    public function buyFree($id)
    {
        $user = auth()->user();
        if (empty($user)) {
            return redirect("/login");
        }

        $query = MeetingPackage::query()->where('enable', true);
        $query->whereHas('creator', function (Builder $query) {
            $query->whereDoesntHave('meeting');

            $query->orWhereHas('meeting', function (Builder $query) {
                $query->where('enable_meeting_packages', true);
            });
        });

        $query->where('id', $id);
        $meetingPackage = $query->first();

        if (!empty($meetingPackage)) {
            if (!empty($meetingPackage->price) and $meetingPackage->price > 0) {
                $toastData = [
                    'title' => trans('cart.fail_purchase'),
                    'msg' => trans('update.meeting_package_not_free'),
                    'status' => 'error'
                ];

                return back()->with(['toast' => $toastData]);
            }

            $orderItem = (new OrderItem());
            $orderItem->user_id = $user->id;
            $orderItem->user = $user;
            $orderItem->meeting_package_id = $meetingPackage->id;
            $orderItem->amount = 0;
            $orderItem->total_amount = 0;
            $orderItem->meetingPackage = $meetingPackage;


            $sale = Sale::create([
                'buyer_id' => $user->id,
                'seller_id' => $meetingPackage->creator_id,
                'meeting_package_id' => $meetingPackage->id,
                'type' => Order::$meetingPackage,
                'payment_method' => Sale::$credit,
                'amount' => 0,
                'total_amount' => 0,
                'created_at' => time(),
            ]);

            Sale::handleSaleNotifications($orderItem, $meetingPackage->creator_id);

            // handle sessions
            (new MeetingPackageSoldMixins())->makeUserSessions($orderItem, $sale);

            $toastData = [
                'title' => trans('public.request_success'),
                'msg' => trans('update.success_pay_msg_for_free_meeting_package'),
                'status' => 'success',
                'code' => 200,
            ];

            return back()->with(['toast' => $toastData]);
        }

        abort(404);
    }

}
