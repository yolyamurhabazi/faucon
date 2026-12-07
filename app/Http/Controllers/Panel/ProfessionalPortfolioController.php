<?php

namespace App\Http\Controllers\Panel;

use App\Http\Controllers\Controller;
use App\Models\ProfessionalProfile;
use App\Models\Skill;
use App\Services\Professional\SkillProgressService;
use Illuminate\Http\Request;
use Illuminate\Support\Str;
use Illuminate\Validation\Rule;

class ProfessionalPortfolioController extends Controller
{
    public function edit()
    {
        abort_if(empty(getFeaturesSettings('professional_portfolio')), 404);
        $this->authorize('panel_professional_portfolio');
        $user = auth()->user();
        $profile = $this->profile($user);

        return view('design_1.panel.professional.portfolio', [
            'pageTitle' => trans('professional.portfolio'),
            'profile' => $profile,
            'skills' => $user->professionalSkills()->with('translations')->orderByPivot('progress', 'desc')->get(),
            'skillCatalog' => Skill::query()->where('active', true)->with('translations')->orderByTranslation('title')->get(),
        ]);
    }

    public function update(Request $request)
    {
        abort_if(empty(getFeaturesSettings('professional_portfolio')), 404);
        $this->authorize('panel_professional_portfolio');
        $user = auth()->user();
        $profile = $this->profile($user);

        $data = $request->validate([
            'slug' => ['required', 'alpha_dash', 'max:100', Rule::unique('professional_profiles')->ignore($profile->id)],
            'professional_title' => 'nullable|string|max:150',
            'summary' => 'nullable|string|max:3000',
            'availability' => 'required|in:unavailable,open_to_work,open_to_freelance,open_to_both',
            'location' => 'nullable|string|max:160',
            'preferred_work_arrangement' => 'nullable|in:on_site,remote,hybrid',
            'preferred_currency' => 'nullable|string|size:3',
            'is_public' => 'nullable|boolean',
            'analytics_consent' => 'nullable|boolean',
        ]);
        $data['is_public'] = $request->boolean('is_public');
        $data['analytics_consent'] = $request->boolean('analytics_consent');
        $profile->update($data);

        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('professional.portfolio_saved'), 'status' => 'success']);
    }

    public function addSkill(Request $request, SkillProgressService $progress)
    {
        abort_if(empty(getFeaturesSettings('professional_skills')), 404);
        $this->authorize('panel_professional_skills');
        $data = $request->validate(['skill_id' => 'required|exists:skills,id', 'level' => 'required|integer|min:1|max:4', 'status' => 'required|in:declared,learning']);
        $progress->record(auth()->user(), (int) $data['skill_id'], $data['status'], (int) $data['level'], $data['status'] === 'learning' ? 25 : 0, 'declaration');
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('professional.skill_added'), 'status' => 'success']);
    }

    public function toggleSkill(int $id)
    {
        abort_if(empty(getFeaturesSettings('professional_skills')), 404);
        $this->authorize('panel_professional_skills');
        $skill = auth()->user()->professionalSkills()->where('skills.id', $id)->firstOrFail();
        auth()->user()->professionalSkills()->updateExistingPivot($id, ['is_visible' => !$skill->pivot->is_visible]);
        return back();
    }

    private function profile($user): ProfessionalProfile
    {
        return ProfessionalProfile::query()->firstOrCreate(['user_id' => $user->id], [
            'public_id' => (string) Str::uuid(),
            'slug' => ProfessionalProfile::query()->where('slug', $user->username)->exists() ? $user->username . '-' . Str::lower(Str::random(5)) : $user->username,
            'professional_title' => $user->headline,
            'summary' => $user->about,
            'preferred_currency' => $user->currency ?: currency($user),
        ]);
    }
}
