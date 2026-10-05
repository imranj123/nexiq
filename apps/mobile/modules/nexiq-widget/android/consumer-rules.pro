# Keep rules for apps that include this module, applied by R8 in release
# builds (android.enableMinifyInReleaseBuilds). Without them the widget never
# draws: Glance renders through WorkManager, which makes these by reflection,
# and R8 had removed their constructors ("Could not create Input Merger
# androidx.work.OverwritingInputMerger"), so the widget stayed on "loading".

# WorkManager instantiates input mergers and workers by class name.
-keep class * extends androidx.work.InputMerger { public <init>(); }
-keep class * extends androidx.work.ListenableWorker {
    public <init>(android.content.Context, androidx.work.WorkerParameters);
}

# Glance creates action callbacks (the refresh button) from their class name.
-keep class * implements androidx.glance.appwidget.action.ActionCallback { public <init>(); }

# The widget's own classes: the receiver and configuration Activity are named
# in the manifest, and its state is read back by key.
-keep class app.nexiq.widget.** { *; }
