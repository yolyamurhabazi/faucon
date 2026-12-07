<?php

namespace Database\Seeders;

use App\Models\WebinarChapterItem;
use Illuminate\Database\Seeder;
use Illuminate\Support\Facades\DB;

class LearnerDemoDataSeeder extends Seeder
{
    private int $now;

    public function run(): void
    {
        $this->now = time();

        $learner = DB::table('users')->where('email', 'user@gmail.com')->first();
        $teacher = DB::table('users')->where('email', 'teacher@gmail.com')->first();

        if (empty($learner) || empty($teacher)) {
            return;
        }

        DB::table('users')->where('id', $learner->id)->update([
            'full_name' => 'Learner Demo',
            'avatar' => '/store/934/setting/avatar.jpg',
            'status' => 'active',
            'updated_at' => $this->now,
        ]);

        $categoryId = $this->upsertId('categories', ['slug' => 'digital-skills'], [
            'order' => 1,
            'cover_image' => '/store/934/hero (14).jpg',
            'enable' => true,
        ]);

        DB::table('category_translations')->updateOrInsert([
            'category_id' => $categoryId,
            'locale' => 'en',
        ], [
            'title' => 'Digital Skills',
            'subtitle' => 'Practical skills for modern work',
        ]);

        $productCategoryId = $this->upsertId('product_categories', [
            'parent_id' => null,
            'order' => 1,
        ], [
            'icon' => null,
        ]);

        DB::table('product_category_translations')->updateOrInsert([
            'product_category_id' => $productCategoryId,
            'locale' => 'en',
        ], [
            'title' => 'Learning Resources',
            'subtitle' => 'Digital and physical learning materials',
            'bottom_seo_title' => 'Learning Resources',
            'bottom_seo_description' => 'Resources that complement the available courses.',
        ]);

        $courseOne = $this->createCourse([
            'slug' => 'python-foundations-demo',
            'teacher_id' => $teacher->id,
            'category_id' => $categoryId,
            'title' => 'Python Foundations',
            'summary' => 'Build a solid programming foundation with practical Python exercises.',
            'description' => '<p>Learn variables, conditions, functions, and data structures through guided examples and hands-on practice.</p>',
            'thumbnail' => '/store/934/Python for Beginners.jpg',
            'cover' => '/store/934/hero (14).jpg',
            'duration' => 180,
            'price' => 0,
        ]);

        $courseTwo = $this->createCourse([
            'slug' => 'remote-team-leadership-demo',
            'teacher_id' => $teacher->id,
            'category_id' => $categoryId,
            'title' => 'Remote Team Leadership',
            'summary' => 'Lead distributed teams with clarity, trust, and measurable outcomes.',
            'description' => '<p>Develop communication routines, feedback habits, and planning systems for high-performing remote teams.</p>',
            'thumbnail' => '/store/929/How to Manage & Influence Your Virtual Team.jpg',
            'cover' => '/store/929/How to Manage & Influence Your Virtual Team_c.jpg.png',
            'duration' => 150,
            'price' => 35,
        ]);

        $chapterOne = $this->createChapter($courseOne, $teacher->id, 'Getting Started');
        $lessonOne = $this->createLesson($courseOne, $chapterOne, $teacher->id, [
            'title' => 'Your First Python Program',
            'summary' => 'Set up your workspace and understand the structure of a simple program.',
            'content' => '<h2>Welcome to Python</h2><p>This lesson introduces the development workflow and guides you through your first working program.</p>',
            'order' => 1,
            'study_time' => 25,
        ]);
        WebinarChapterItem::makeItem($teacher->id, $chapterOne, $lessonOne, WebinarChapterItem::$chapterTextLesson);

        $quizId = $this->createQuiz($courseOne, $chapterOne, $teacher->id);
        WebinarChapterItem::makeItem($teacher->id, $chapterOne, $quizId, WebinarChapterItem::$chapterQuiz);

        $assignmentId = $this->createAssignment($courseOne, $chapterOne, $teacher->id);
        WebinarChapterItem::makeItem($teacher->id, $chapterOne, $assignmentId, WebinarChapterItem::$chapterAssignment);

        $chapterTwo = $this->createChapter($courseTwo, $teacher->id, 'Leading with Clarity');
        $lessonTwo = $this->createLesson($courseTwo, $chapterTwo, $teacher->id, [
            'title' => 'Communication Rhythms',
            'summary' => 'Create predictable communication patterns without increasing meeting fatigue.',
            'content' => '<h2>Build a healthy communication rhythm</h2><p>Use concise updates, focused meetings, and explicit ownership to keep a remote team aligned.</p>',
            'order' => 1,
            'study_time' => 30,
        ]);
        WebinarChapterItem::makeItem($teacher->id, $chapterTwo, $lessonTwo, WebinarChapterItem::$chapterTextLesson);

        $sessionId = $this->createUpcomingSession($courseTwo, $chapterTwo, $teacher->id);
        WebinarChapterItem::makeItem($teacher->id, $chapterTwo, $sessionId, WebinarChapterItem::$chapterSession);

        foreach ([$courseOne, $courseTwo] as $courseId) {
            DB::table('sales')->updateOrInsert([
                'buyer_id' => $learner->id,
                'webinar_id' => $courseId,
                'type' => 'webinar',
            ], [
                'seller_id' => $teacher->id,
                'payment_method' => 'credit',
                'amount' => 0,
                'tax' => 0,
                'commission' => 0,
                'discount' => 0,
                'total_amount' => 0,
                'manual_added' => true,
                'access_to_purchased_item' => true,
                'created_at' => $this->now - 86400 * 14,
                'refund_at' => null,
            ]);
        }

        DB::table('course_learning')->updateOrInsert([
            'user_id' => $learner->id,
            'text_lesson_id' => $lessonOne,
        ], [
            'file_id' => null,
            'session_id' => null,
            'created_at' => $this->now - 3600,
        ]);

        DB::table('time_spent_on_courses')
            ->where('user_id', $learner->id)
            ->where('course_id', $courseOne)
            ->delete();

        foreach ([35, 18, 9] as $daysAgo) {
            $entry = strtotime("-{$daysAgo} days 10:00");
            DB::table('time_spent_on_courses')->updateOrInsert([
                'user_id' => $learner->id,
                'course_id' => $courseOne,
                'entry_time' => $entry,
            ], [
                'page' => 'learning_page',
                'exit_time' => $entry + 2700,
                'seconds_spent' => 2700,
            ]);
        }

        DB::table('course_noticeboards')->updateOrInsert([
            'webinar_id' => $courseOne,
            'title' => 'Welcome to your learning space',
        ], [
            'creator_id' => $teacher->id,
            'color' => 'info',
            'message' => 'Start with the first lesson, then complete the quiz and practical assignment.',
            'created_at' => $this->now - 7200,
        ]);

        DB::table('noticeboards')->updateOrInsert([
            'webinar_id' => $courseOne,
            'title' => 'Welcome to your learner dashboard',
        ], [
            'organ_id' => null,
            'instructor_id' => $teacher->id,
            'user_id' => $learner->id,
            'type' => 'students',
            'sender' => 'FAUCON TECH Team',
            'sender_id' => $teacher->id,
            'sender_type' => 'instructor',
            'message' => 'Your demonstration courses, quiz, assignment, and live session are ready to explore.',
            'created_at' => $this->now - 3600,
        ]);
    }

    private function createCourse(array $data): int
    {
        $courseId = $this->upsertId('webinars', ['slug' => $data['slug']], [
            'teacher_id' => $data['teacher_id'],
            'creator_id' => $data['teacher_id'],
            'category_id' => $data['category_id'],
            'type' => 'course',
            'private' => false,
            'start_date' => $this->now - 86400 * 30,
            'duration' => $data['duration'],
            'timezone' => 'Africa/Johannesburg',
            'thumbnail' => $data['thumbnail'],
            'image_cover' => $data['cover'],
            'capacity' => 100,
            'price' => $data['price'],
            'support' => true,
            'certificate' => true,
            'downloadable' => false,
            'subscribe' => false,
            'forum' => true,
            'status' => 'active',
            'created_at' => $this->now - 86400 * 30,
            'updated_at' => $this->now,
        ]);

        DB::table('webinar_translations')->updateOrInsert([
            'webinar_id' => $courseId,
            'locale' => 'en',
        ], [
            'title' => $data['title'],
            'seo_description' => $data['summary'],
            'summary' => $data['summary'],
            'description' => $data['description'],
        ]);

        return $courseId;
    }

    private function createChapter(int $courseId, int $teacherId, string $title): int
    {
        $chapterId = $this->upsertId('webinar_chapters', [
            'webinar_id' => $courseId,
            'order' => 1,
        ], [
            'user_id' => $teacherId,
            'check_all_contents_pass' => false,
            'status' => 'active',
            'created_at' => $this->now,
        ]);

        DB::table('webinar_chapter_translations')->updateOrInsert([
            'webinar_chapter_id' => $chapterId,
            'locale' => 'en',
        ], ['title' => $title]);

        return $chapterId;
    }

    private function createLesson(int $courseId, int $chapterId, int $teacherId, array $data): int
    {
        $lessonId = $this->upsertId('text_lessons', [
            'webinar_id' => $courseId,
            'chapter_id' => $chapterId,
            'order' => $data['order'],
        ], [
            'creator_id' => $teacherId,
            'study_time' => $data['study_time'],
            'accessibility' => 'free',
            'check_previous_parts' => false,
            'status' => 'active',
            'created_at' => $this->now,
            'updated_at' => $this->now,
        ]);

        DB::table('text_lesson_translations')->updateOrInsert([
            'text_lesson_id' => $lessonId,
            'locale' => 'en',
        ], [
            'title' => $data['title'],
            'summary' => $data['summary'],
            'content' => $data['content'],
        ]);

        return $lessonId;
    }

    private function createQuiz(int $courseId, int $chapterId, int $teacherId): int
    {
        $quizId = $this->upsertId('quizzes', [
            'webinar_id' => $courseId,
            'chapter_id' => $chapterId,
        ], [
            'creator_id' => $teacherId,
            'time' => 10,
            'attempt' => 3,
            'pass_mark' => 6,
            'certificate' => false,
            'status' => 'active',
            'total_mark' => 10,
            'created_at' => $this->now,
            'updated_at' => $this->now,
        ]);

        DB::table('quiz_translations')->updateOrInsert([
            'quiz_id' => $quizId,
            'locale' => 'en',
        ], [
            'title' => 'Python Foundations Check',
            'description' => 'A short knowledge check for the first module.',
        ]);

        $questionId = $this->upsertId('quizzes_questions', [
            'quiz_id' => $quizId,
            'order' => 1,
        ], [
            'creator_id' => $teacherId,
            'grade' => 10,
            'type' => 'multiple',
            'created_at' => $this->now,
            'updated_at' => $this->now,
        ]);

        DB::table('quiz_question_translations')->updateOrInsert([
            'quizzes_question_id' => $questionId,
            'locale' => 'en',
        ], ['title' => 'Which function displays text in Python?']);

        // Recreate this small demo answer set on every run. The `correct` flag is
        // not a unique answer key because a question can have several distractors.
        $answerIds = DB::table('quizzes_questions_answers')
            ->where('question_id', $questionId)
            ->pluck('id');

        if ($answerIds->isNotEmpty()) {
            DB::table('quizzes_questions_answer_translations')
                ->whereIn('quizzes_questions_answer_id', $answerIds)
                ->delete();
            DB::table('quizzes_questions_answers')
                ->whereIn('id', $answerIds)
                ->delete();
        }

        foreach ([['print()', true], ['echo()', false], ['show()', false]] as [$title, $correct]) {
            $answerId = DB::table('quizzes_questions_answers')->insertGetId([
                'question_id' => $questionId,
                'creator_id' => $teacherId,
                'correct' => $correct,
                'created_at' => $this->now,
                'updated_at' => $this->now,
            ]);
            DB::table('quizzes_questions_answer_translations')->updateOrInsert([
                'quizzes_questions_answer_id' => $answerId,
                'locale' => 'en',
            ], ['title' => $title]);
        }

        return $quizId;
    }

    private function createAssignment(int $courseId, int $chapterId, int $teacherId): int
    {
        $assignmentId = $this->upsertId('webinar_assignments', [
            'webinar_id' => $courseId,
            'chapter_id' => $chapterId,
        ], [
            'creator_id' => $teacherId,
            'grade' => 20,
            'pass_grade' => 12,
            'deadline' => 21,
            'attempts' => 3,
            'status' => 'active',
            'created_at' => $this->now,
        ]);

        DB::table('webinar_assignment_translations')->updateOrInsert([
            'webinar_assignment_id' => $assignmentId,
            'locale' => 'en',
        ], [
            'title' => 'Build a Personal Learning Tracker',
            'description' => 'Create a small Python script that records completed study sessions and calculates total study time.',
        ]);

        return $assignmentId;
    }

    private function createUpcomingSession(int $courseId, int $chapterId, int $teacherId): int
    {
        $sessionId = $this->upsertId('sessions', [
            'webinar_id' => $courseId,
            'chapter_id' => $chapterId,
        ], [
            'creator_id' => $teacherId,
            'date' => $this->now + 86400 * 5,
            'duration' => 60,
            'link' => 'https://example.com/demo-live-session',
            'session_api' => 'local',
            'order' => 2,
            'status' => 'active',
            'created_at' => $this->now,
            'updated_at' => $this->now,
        ]);

        DB::table('session_translations')->updateOrInsert([
            'session_id' => $sessionId,
            'locale' => 'en',
        ], [
            'title' => 'Live Leadership Workshop',
            'description' => 'A guided workshop on feedback and delegation for remote teams.',
        ]);

        return $sessionId;
    }

    private function upsertId(string $table, array $identity, array $values): int
    {
        DB::table($table)->updateOrInsert($identity, $values);

        return (int) DB::table($table)->where($identity)->value('id');
    }
}
