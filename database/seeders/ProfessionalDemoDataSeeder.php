<?php

namespace Database\Seeders;

use App\Models\FreelanceMission;
use App\Models\FreelanceService;
use App\Models\FreelanceServicePackage;
use App\Models\Job;
use App\Models\ImpactGoal;
use App\Models\ProfessionalPost;
use App\Models\ProfessionalPostMedia;
use App\Models\ProfessionalProfile;
use App\Models\ProfessionalProject;
use App\Models\ProfessionalStory;
use App\Models\Skill;
use App\Models\Startup;
use App\Models\Translation\JobTranslation;
use App\Models\Webinar;
use App\Services\Professional\SkillProgressService;
use App\Services\Impact\ImpactPathService;
use App\User;
use Illuminate\Database\Seeder;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;

class ProfessionalDemoDataSeeder extends Seeder
{
    public function run(): void
    {
        $learner = User::query()->where('email', 'user@gmail.com')->first();
        $teacher = User::query()->where('email', 'teacher@gmail.com')->first() ?: User::query()->where('role_name', 'teacher')->first();
        if (!$learner || !$teacher || !DB::table('skills')->exists()) {
            return;
        }

        $profile = ProfessionalProfile::query()->firstOrNew(['user_id' => $learner->id]);
        $profile->public_id ??= (string) Str::uuid();
        $profile->fill([
            'slug' => 'learner-demo-portfolio', 'professional_title' => 'Junior Python Developer & Learning Designer',
            'summary' => 'A motivated learner building practical Python, data and project leadership skills through verified courses and portfolio projects.',
            'availability' => 'open_to_both', 'location' => 'Johannesburg, South Africa', 'preferred_work_arrangement' => 'remote',
            'preferred_currency' => 'USD', 'is_public' => true, 'analytics_consent' => true,
        ])->save();

        $python = Skill::query()->where('slug', 'python')->first();
        $web = Skill::query()->where('slug', 'web-development')->first();
        $data = Skill::query()->where('slug', 'data-analysis')->first();
        $leadership = Skill::query()->where('slug', 'leadership')->first();
        $projectManagement = Skill::query()->where('slug', 'project-management')->first();
        $entrepreneurship = Skill::query()->where('slug', 'entrepreneurship')->first();

        $pythonCourse = Webinar::query()->where('slug', 'python-foundations-demo')->first();
        $leadershipCourse = Webinar::query()->where('slug', 'remote-team-leadership-demo')->first();
        if ($pythonCourse) {
            $pythonCourse->professionalSkills()->syncWithoutDetaching([
                $python->id => ['importance' => 'required', 'target_level' => 2, 'weight' => 5],
                $data->id => ['importance' => 'related', 'target_level' => 1, 'weight' => 2],
            ]);
            app(SkillProgressService::class)->syncCourseProgress($learner, $pythonCourse, 65);
        }
        if ($leadershipCourse) {
            $leadershipCourse->professionalSkills()->syncWithoutDetaching([
                $leadership->id => ['importance' => 'required', 'target_level' => 2, 'weight' => 5],
                $projectManagement->id => ['importance' => 'preferred', 'target_level' => 1, 'weight' => 3],
            ]);
            app(SkillProgressService::class)->syncCourseProgress($learner, $leadershipCourse, 25);
        }

        app(SkillProgressService::class)->record($learner, $web->id, 'demonstrated', 2, 75, 'project', null, $learner->id, true);

        $project = ProfessionalProject::query()->firstOrNew(['slug' => 'learning-progress-tracker-demo']);
        $project->public_id ??= (string) Str::uuid();
        $project->fill([
            'owner_id' => $learner->id, 'title' => 'Learning Progress Tracker',
            'summary' => 'A responsive dashboard for monitoring courses, skills and weekly learning goals.',
            'description' => 'This portfolio project demonstrates Python fundamentals, data visualization and web interface design.',
            'demo_url' => url('/panel'), 'visibility' => 'public', 'status' => 'published', 'looking_for_collaborators' => true,
        ])->save();
        $project->skills()->syncWithoutDetaching([$python->id => ['importance' => 'related', 'target_level' => 2, 'weight' => 4], $web->id => ['importance' => 'related', 'target_level' => 2, 'weight' => 4]]);

        $socialPosts = [
            [$learner, 'I just published my Learning Progress Tracker project. I am looking for feedback and collaborators! #BuildInPublic #EdTech'],
            [$teacher, 'What makes feedback useful? It should be timely, specific and connected to the skill the learner is practicing. What would you add? #LearningDesign'],
            [$learner, 'This week I completed a new Python data visualization milestone. The most useful lesson was to design the question before choosing the chart. #Python #Data'],
            [$teacher, 'A strong portfolio does not only show the final image. Explain the problem, your decisions, the constraints and the measurable result. #Career'],
            [$learner, 'I am forming a small team to test an offline-first learning experience for low-connectivity communities. Designers and mobile developers are welcome. #Collaboration'],
            [$teacher, 'New research discussion: how can verified project evidence complement traditional certificates without creating another opaque score? #Research'],
            [$learner, 'Today I practiced a client discovery interview and documented the questions that uncovered the real need behind the requested feature. #Freelance'],
            [$teacher, 'Remote teams work better when expectations, decision rights and response times are explicit. A short working agreement can prevent many conflicts. #Leadership'],
        ];
        $createdSocialPosts = collect();
        foreach ($socialPosts as $index => [$author, $body]) {
            $createdSocialPosts->push(ProfessionalPost::query()->updateOrCreate(['author_id' => $author->id, 'body' => $body], [
                'post_type' => 'post', 'visibility' => 'public', 'status' => 'published', 'lifecycle_status' => 'published',
                'comments_enabled' => true, 'media_status' => 'none', 'language' => 'en',
                'published_at' => now()->subMinutes(($index + 1) * 19), 'last_activity_at' => now()->subMinutes(($index + 1) * 13),
            ]));
        }

        $demoMedia = [
            [
                'source' => public_path('store/landing_builder/landing_9/269/sub1_D2q.jpg'),
                'path' => 'demo/network/video-editing-workspace.jpg',
                'caption' => 'A practical creative workspace built through project-based learning.',
                'post_index' => 0,
                'author' => $learner,
            ],
            [
                'source' => public_path('store/landing_builder/landing_9/271/team_podcast_aDG.jpg'),
                'path' => 'demo/network/collaborative-podcast.jpg',
                'caption' => 'Collaboration, communication and knowledge sharing in action.',
                'post_index' => 4,
                'author' => $teacher,
            ],
            [
                'source' => public_path('store/landing_builder/landing_9/269/sub2_Gbq.jpg'),
                'path' => 'demo/network/remote-learning-focus.jpg',
                'caption' => 'Focused remote learning and career development.',
                'post_index' => null,
                'author' => $learner,
            ],
            [
                'source' => public_path('store/landing_builder/landing_9/269/sub3_z8V.jpg'),
                'path' => 'demo/network/knowledge-sharing-session.jpg',
                'caption' => 'Sharing practical lessons with the professional community.',
                'post_index' => null,
                'author' => $teacher,
            ],
        ];
        $socialDisk = (string) config('filesystems.social_upload_disk', 'social');
        foreach ($demoMedia as $item) {
            if (!is_file($item['source'])) {
                continue;
            }

            $contents = file_get_contents($item['source']);
            Storage::disk($socialDisk)->put($item['path'], $contents);
            [$width, $height] = getimagesize($item['source']) ?: [null, null];
            $post = $item['post_index'] === null ? null : $createdSocialPosts->get($item['post_index']);

            if ($post) {
                ProfessionalPostMedia::query()->updateOrCreate([
                    'post_id' => $post->id,
                    'path' => $item['path'],
                ], [
                    'type' => 'image',
                    'url' => '',
                    'title' => $item['caption'],
                    'order' => 0,
                    'disk' => $socialDisk,
                    'original_name' => basename($item['source']),
                    'mime_type' => 'image/jpeg',
                    'checksum' => hash('sha256', $contents),
                    'size_bytes' => strlen($contents),
                    'width' => $width,
                    'height' => $height,
                    'orientation' => $width >= $height ? 'landscape' : 'portrait',
                    'alt_text' => $item['caption'],
                    'caption' => $item['caption'],
                    'status' => 'ready',
                ]);
                $post->update(['media_status' => 'ready']);
            }

            ProfessionalStory::query()->updateOrCreate([
                'author_id' => $item['author']->id,
                'path' => $item['path'],
            ], [
                'caption' => $item['caption'],
                'media_type' => 'image',
                'disk' => $socialDisk,
                'mime_type' => 'image/jpeg',
                'size_bytes' => strlen($contents),
                'visibility' => 'public',
                'status' => 'published',
                'expires_at' => now()->addDay(),
            ]);
        }

        $startup = Startup::query()->firstOrNew(['slug' => 'learnflow-africa-demo']);
        $startup->public_id ??= (string) Str::uuid();
        $startup->fill([
            'owner_id' => $learner->id, 'name' => 'LearnFlow Africa',
            'tagline' => 'Skills-first learning and career mobility for African talent.', 'pitch' => 'LearnFlow connects verified learning outcomes to projects, mentors and employment opportunities.',
            'sector' => 'EdTech', 'stage' => 'mvp', 'country' => 'ZA', 'website' => url('/'), 'pitch_visibility' => 'public',
            'traction' => ['learners' => 120, 'pilot_partners' => 3], 'status' => 'published',
        ])->save();
        $startup->members()->syncWithoutDetaching([$learner->id => ['role' => 'owner', 'title' => 'Founder', 'status' => 'active']]);

        $mission = FreelanceMission::query()->firstOrNew(['slug' => 'python-dashboard-prototype-demo']);
        $mission->public_id ??= (string) Str::uuid();
        $mission->fill([
            'client_id' => $teacher->id, 'title' => 'Build a Python Learning Analytics Dashboard',
            'description' => 'Create a responsive dashboard that summarizes learner progress, assessment outcomes and engagement trends.',
            'budget_min_minor' => 45000, 'budget_max_minor' => 80000, 'currency' => 'USD', 'budget_type' => 'fixed',
            'deadline' => now()->addDays(30)->toDateString(), 'visibility' => 'public', 'status' => 'published',
        ])->save();
        $mission->skills()->syncWithoutDetaching([$python->id => ['importance' => 'required', 'target_level' => 2, 'weight' => 5], $data->id => ['importance' => 'preferred', 'target_level' => 1, 'weight' => 3]]);

        $service = FreelanceService::query()->firstOrNew(['slug' => 'interactive-learning-dashboard-demo']);
        $service->public_id ??= (string) Str::uuid();
        $service->fill([
            'freelancer_id' => $learner->id, 'title' => 'I will build an interactive learning dashboard',
            'description' => 'Design and implementation of a clean responsive learning or analytics dashboard using your data and branding.', 'status' => 'published',
        ])->save();
        FreelanceServicePackage::query()->updateOrCreate(['service_id' => $service->id, 'tier' => 'basic'], ['title' => 'Starter dashboard', 'description' => 'One responsive dashboard page', 'price_minor' => 15000, 'currency' => 'USD', 'delivery_days' => 7, 'revisions' => 2, 'deliverables' => ['Responsive page', 'Source files']]);
        $service->skills()->syncWithoutDetaching([$web->id => ['importance' => 'required', 'target_level' => 2, 'weight' => 5], $data->id => ['importance' => 'preferred', 'target_level' => 1, 'weight' => 2]]);

        $jobCategoryId = DB::table('job_category_translations')->where('locale', 'en')->where('title', 'Technology')->value('job_category_id');
        if (!$jobCategoryId) {
            $jobCategoryId = DB::table('job_categories')->insertGetId(['enable' => true, 'order' => 1]);
        } else {
            DB::table('job_categories')->where('id', $jobCategoryId)->update(['enable' => true, 'order' => 1]);
        }
        DB::table('job_category_translations')->updateOrInsert(['job_category_id' => $jobCategoryId, 'locale' => 'en'], ['title' => 'Technology']);
        DB::table('job_category_translations')->updateOrInsert(['job_category_id' => $jobCategoryId, 'locale' => 'fr'], ['title' => 'Technologie']);
        $job = Job::query()->updateOrCreate(['slug' => 'junior-python-learning-developer-demo'], [
            'creator_id' => $teacher->id, 'category_id' => $jobCategoryId, 'company_size' => 20, 'hiring_count' => 2,
            'hiring_end_date' => time() + 30 * 86400, 'private' => false, 'work_arrangement' => 'remote', 'payment_type' => 'range',
            'min_salary' => 1200, 'max_salary' => 2200, 'payment_period' => 'month', 'currency' => 'USD', 'status' => 'publish', 'created_at' => time(), 'updated_at' => time(),
        ]);
        JobTranslation::query()->updateOrCreate(['job_id' => $job->id, 'locale' => 'en'], ['title' => 'Junior Python Learning Developer', 'summary' => 'Build learner-facing tools and analytics.', 'description' => 'Join a remote EdTech team building practical tools for learners and instructors.']);
        JobTranslation::query()->updateOrCreate(['job_id' => $job->id, 'locale' => 'fr'], ['title' => 'Développeur Python junior pour l\'apprentissage', 'summary' => 'Construire des outils et analyses destinés aux apprenants.', 'description' => 'Rejoignez une équipe EdTech à distance qui conçoit des outils pratiques pour les apprenants et les formateurs.']);
        $job->professionalSkills()->syncWithoutDetaching([
            $python->id => ['importance' => 'required', 'target_level' => 2, 'weight' => 5],
            $web->id => ['importance' => 'required', 'target_level' => 2, 'weight' => 5],
            $data->id => ['importance' => 'preferred', 'target_level' => 1, 'weight' => 2],
        ]);

        $goal = ImpactGoal::query()->firstOrNew(['user_id' => $learner->id, 'title' => 'Become a Junior Python Learning Developer']);
        $goal->fill([
            'goal_type' => 'career_job', 'target_role' => 'Junior Python Learning Developer', 'target_country' => 'ZA',
            'work_arrangement' => 'remote', 'preferred_language' => 'en', 'strategy' => 'remote', 'weekly_hours' => 8,
            'currency' => 'USD', 'target_date' => now()->addMonths(6)->toDateString(), 'status' => 'active', 'insights_enabled' => true,
        ])->save();
        $goal->skills()->sync([
            $python->id => ['importance' => 'required', 'target_level' => 2, 'source' => 'recommended'],
            $web->id => ['importance' => 'required', 'target_level' => 2, 'source' => 'recommended'],
            $data->id => ['importance' => 'preferred', 'target_level' => 2, 'source' => 'recommended'],
        ]);
        if (!$goal->paths()->where('status', 'active')->exists()) {
            app(ImpactPathService::class)->generate($goal);
        }
    }
}
