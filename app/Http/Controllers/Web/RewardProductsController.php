<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Http\Controllers\Web\Concerns\UsesSingleCatalogSearch;
use App\Models\Product;
use App\Models\ProductCategory;
use Illuminate\Http\Request;

class RewardProductsController extends Controller
{
    use UsesSingleCatalogSearch;

    public function index(Request $request)
    {
        $this->prepareSingleCatalogSearch($request);
        $query = Product::where('products.status', Product::$active)
            ->where('ordering', true)
            ->whereNotNull('point');

        $productController = new ProductController();

        $query = $productController->handleFilters($request, $query, true);

        $products = $query->paginate(9)->withQueryString();

        $seoSettings = getSeoMetas('reward_products');
        $pageTitle = $seoSettings['title'] ?? '';
        $pageDescription = $seoSettings['description'] ?? '';
        $pageRobot = getPageRobot('reward_products');

        $data = [
            'pageTitle' => $pageTitle,
            'pageDescription' => $pageDescription,
            'pageRobot' => $pageRobot,
            'seoSettings' => $seoSettings,
            'pageBasePath' => '/reward-products',
            'pageBottomSeoContent' => null,
            'productsCount' => $products->total(),
            'total' => $products->total(),
            'products' => collect($products->items()),
            'pagination' => $products->links(),
            'isRewardProducts' => true
        ];

        return view('design_1.web.products.lists.index', $data);
    }
}
