<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Models\PortfolioVisit;
use App\Models\ProfessionalProfile;
use App\Services\Professional\ReputationService;
use App\Services\Professional\ProfessionalAccessService;
use Barryvdh\DomPDF\Facade\Pdf;
use Illuminate\Http\Request;
use SimpleSoftwareIO\QrCode\Facades\QrCode;

class ProfessionalPortfolioController extends Controller
{
    public function show(Request $request, string $slug, ReputationService $reputation, ProfessionalAccessService $access)
    {
        abort_if(empty(getFeaturesSettings('professional_portfolio')), 404);
        $profile = ProfessionalProfile::query()->where('slug', $slug)->where('is_public', true)
            ->with(['user.professionalSkills.translations', 'user.certificates', 'user.professionalProjects.media', 'user.freelanceServices.packages', 'user.startups',
                'user.researchRecords' => fn ($q) => $q->publicCatalog()->with(['translations', 'contributors', 'subjects.translations'])->latest('published_at')])->firstOrFail();
        abort_if(auth()->check() && $access->usersAreBlocked((int) auth()->id(), (int) $profile->user_id), 404);

        if ($profile->analytics_consent) {
            PortfolioVisit::query()->create([
                'professional_profile_id' => $profile->id,
                'source' => in_array($request->query('source'), ['qr', 'share', 'search']) ? $request->query('source') : 'profile',
                'visitor_hash' => hash('sha256', ($request->ip() ?: '') . '|' . ($request->userAgent() ?: '')),
                'referrer' => substr((string) $request->headers->get('referer'), 0, 255),
            ]);
        }

        return view('design_1.web.professional.portfolio', [
            'pageTitle' => $profile->user->full_name . ' — ' . trans('professional.portfolio'),
            'profile' => $profile,
            'reputation' => $reputation->dimensions($profile->user),
        ]);
    }

    public function redirectByPublicId(string $publicId)
    {
        $profile = ProfessionalProfile::query()->where('public_id', $publicId)->where('is_public', true)->firstOrFail();
        return redirect("/portfolio/{$profile->slug}?source=qr");
    }

    public function qr(string $publicId)
    {
        $profile = ProfessionalProfile::query()->where('public_id', $publicId)->where('is_public', true)->firstOrFail();
        return response(QrCode::format('svg')->size(280)->margin(1)->generate(url("/qr/{$profile->public_id}")), 200, ['Content-Type' => 'image/svg+xml']);
    }

    public function print(string $slug, ReputationService $reputation)
    {
        $profile = $this->printableProfile($slug);
        return view('design_1.web.professional.portfolio_print', ['profile' => $profile, 'reputation' => $reputation->dimensions($profile->user)]);
    }

    public function pdf(string $slug, ReputationService $reputation)
    {
        $profile = $this->printableProfile($slug);
        return Pdf::loadView('design_1.web.professional.portfolio_pdf', [
            'profile' => $profile,
            'reputation' => $reputation->dimensions($profile->user),
        ])->setPaper('a4')->download($profile->slug . '-portfolio.pdf');
    }

    private function printableProfile(string $slug): ProfessionalProfile
    {
        abort_if(empty(getFeaturesSettings('professional_portfolio')), 404);
        return ProfessionalProfile::query()->where('slug', $slug)->where('is_public', true)
            ->with(['user.professionalSkills.translations', 'user.certificates.webinar.translations', 'user.professionalProjects.skills.translations'])
            ->firstOrFail();
    }
}
