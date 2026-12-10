#include "preview/preview.h"

#include <gtest/gtest.h>

#include <algorithm>
#include <cstdlib>
#include <filesystem>
#include <fstream>
#include <iterator>

#include "media/picture.h"
#include "platform/display.h"

namespace nexiq {
namespace {

const std::filesystem::path contract =
    std::filesystem::path(NEXIQ_ASSET_DIR) / "../../protocol/shell-preview";

Json read(const std::filesystem::path& path) {
  std::ifstream in(path);
  return Json::parse(in);
}

// The parts of JSON Schema the preview contract uses: type, required,
// properties, additionalProperties, items, minItems, maxItems, enum,
// minimum, maximum, $ref (local and to scene.json).
class Validator {
 public:
  Validator(Json scene, Json tree) : scene_(std::move(scene)), tree_(std::move(tree)) {}

  void check(const Json& value, const Json& schema, const Json& root, const std::string& at,
             std::vector<std::string>& errors) const {
    if (schema.contains("$ref")) {
      const std::string ref = schema["$ref"];
      if (ref == "scene.json") return check(value, scene_, scene_, at, errors);
      const Json& target = root.at(Json::json_pointer(ref.substr(1)));
      return check(value, target, root, at, errors);
    }
    if (schema.contains("type") && !is(value, schema["type"])) {
      errors.push_back(at + ": not a " + schema["type"].get<std::string>());
      return;
    }
    if (schema.contains("enum") && std::ranges::find(schema["enum"], value) == schema["enum"].end()) {
      errors.push_back(at + ": not one of " + schema["enum"].dump());
    }
    if (value.is_number()) {
      if (schema.contains("minimum") && value.get<double>() < schema["minimum"].get<double>()) {
        errors.push_back(at + ": below the minimum");
      }
      if (schema.contains("maximum") && value.get<double>() > schema["maximum"].get<double>()) {
        errors.push_back(at + ": above the maximum");
      }
    }
    if (value.is_object()) {
      for (const auto& name : schema.value("required", Json::array())) {
        if (!value.contains(name.get<std::string>()))
          errors.push_back(at + ": missing " + name.get<std::string>());
      }
      const Json properties = schema.value("properties", Json::object());
      for (const auto& [key, v] : value.items()) {
        if (properties.contains(key)) {
          check(v, properties[key], root, at + "." + key, errors);
        } else if (schema.value("additionalProperties", true) == false) {
          errors.push_back(at + ": unexpected " + key);
        }
      }
    }
    if (value.is_array()) {
      if (schema.contains("minItems") && value.size() < schema["minItems"].get<size_t>()) {
        errors.push_back(at + ": too few items");
      }
      if (schema.contains("maxItems") && value.size() > schema["maxItems"].get<size_t>()) {
        errors.push_back(at + ": too many items");
      }
      if (schema.contains("items")) {
        for (size_t i = 0; i < value.size(); ++i) {
          check(value[i], schema["items"], root, at + "[" + std::to_string(i) + "]", errors);
        }
      }
    }
  }

  std::vector<std::string> scene_errors(const Json& v) const { return run(v, scene_); }
  std::vector<std::string> tree_errors(const Json& v) const { return run(v, tree_); }

 private:
  static bool is(const Json& v, const std::string& type) {
    if (type == "object") return v.is_object();
    if (type == "array") return v.is_array();
    if (type == "string") return v.is_string();
    if (type == "boolean") return v.is_boolean();
    if (type == "integer") return v.is_number_integer();
    if (type == "number") return v.is_number();
    return false;
  }

  std::vector<std::string> run(const Json& v, const Json& schema) const {
    std::vector<std::string> errors;
    check(v, schema, schema, "$", errors);
    return errors;
  }

  Json scene_;
  Json tree_;
};

Validator validator() {
  return {read(contract / "schemas/scene.schema.json"), read(contract / "schemas/tree.schema.json")};
}

TEST(PreviewContract, FixturesFollowTheSchemas) {
  const Validator v = validator();
  for (const auto& entry : std::filesystem::directory_iterator(contract / "fixtures")) {
    const Json fixture = read(entry.path());
    const auto name = entry.path().filename().string();
    const auto errors = name.starts_with("tree") ? v.tree_errors(fixture) : v.scene_errors(fixture);
    EXPECT_TRUE(errors.empty()) << name << ": " << (errors.empty() ? "" : errors.front());
  }
}

TEST(PreviewContract, TheValidatorCatchesMistakes) {
  const Validator v = validator();
  EXPECT_FALSE(v.scene_errors({{"fixture", "default"}}).empty()) << "no screen";
  EXPECT_FALSE(v.scene_errors({{"screen", "x"}, {"board", "pi9"}}).empty());
  EXPECT_FALSE(v.scene_errors({{"screen", "x"}, {"colour", "red"}}).empty());
}

TEST(PreviewContract, ScenesReadBackAsWritten) {
  const Scene s = scene_from(read(contract / "fixtures/scene-sample.json"));
  EXPECT_EQ(s.screen, "sample");
  EXPECT_EQ(s.fixture, "second");
  EXPECT_EQ(s.board, "pi3");
  EXPECT_EQ(scene_from(to_json(s)).fixture, "second");
  EXPECT_THROW(scene_from({{"screen", "sample"}, {"size", {{"width", 1}, {"height", 1}}}}),
               std::invalid_argument);
}

TEST(PreviewContract, ListNamesEveryScreenAndFixture) {
  const Json list = list_screens();
  ASSERT_FALSE(list["screens"].empty());
  EXPECT_NE(list.dump().find("\"id\":\"sample\""), std::string::npos);
  EXPECT_NE(list.dump().find("\"id\":\"boot\""), std::string::npos);
}

#if defined(NEXIQ_HEADLESS)
TEST(Preview, SameSceneSameBytesAndAValidTree) {
  auto display = open_display(Backend::headless, {16, 16});
  const Scene scene = scene_from(read(contract / "fixtures/scene-inline-state.json"));
  const Rendered a = render(scene);
  const Rendered b = render(scene);
  EXPECT_EQ(a.png, b.png);
  EXPECT_EQ(a.tree, b.tree);
  ASSERT_GT(a.png.size(), 1000u);
  EXPECT_EQ(a.png[1], 'P');

  const auto errors = validator().tree_errors(a.tree);
  EXPECT_TRUE(errors.empty()) << errors.front();
  const std::string dump = a.tree.dump();
  EXPECT_NE(dump.find("\"Patio\""), std::string::npos);
  EXPECT_NE(dump.find("\"focused\":true"), std::string::npos);
}

// U-Boot paints this file before Linux starts, and the shell's first frame
// must be the same picture, or the boot shows a seam. Compared by pixel, not
// by byte: llvmpipe rounds a little differently on amd64 and arm64 (up to 3
// in 255 in 70 values), which is invisible (the Pi draws with its own GPU anyway).
TEST(Preview, UBootsSplashIsTheShellsFirstFrame) {
  auto display = open_display(Backend::headless, {16, 16});
  const Rendered now = render(
      scene_from({{"screen", "boot"}, {"fixture", "still"}, {"size", {{"width", 1920}, {"height", 1080}}}}));
  const auto committed = std::filesystem::path(NEXIQ_ASSET_DIR) / "boot/splash-1920x1080.png";
  std::ifstream in(committed, std::ios::binary);
  const std::vector<uint8_t> bytes{std::istreambuf_iterator<char>(in), std::istreambuf_iterator<char>()};
  const auto want = decode_picture(bytes, {1920, 1080}, Fit::contain);
  const auto got = decode_picture(now.png, {1920, 1080}, Fit::contain);
  ASSERT_TRUE(want && got);
  ASSERT_EQ(want->size.width, got->size.width);
  ASSERT_EQ(want->size.height, got->size.height);
  int worst = 0;
  size_t off = 0;
  for (size_t i = 0; i < want->rgba.size(); ++i) {
    const int d = std::abs(int(want->rgba[i]) - int(got->rgba[i]));
    worst = std::max(worst, d);
    off += d > 3;
  }
  EXPECT_LE(worst, 3)
      << off << " channel values differ by more than 3. regenerate: nexiq-preview render "
      << "--screen boot --fixture still --size 1920x1080 --png assets/boot/splash-1920x1080.png";
}

TEST(Preview, TheBootActivityLineMovesAfterTheSplash) {
  auto display = open_display(Backend::headless, {16, 16});
  auto scene = scene_from({{"screen", "boot"}});
  const auto first = render(scene);
  scene.time_ms = 250;
  const auto later = render(scene);
  EXPECT_NE(first.png, later.png);
}

TEST(Preview, AnUnknownScreenOrFixtureIsAClearError) {
  auto display = open_display(Backend::headless, {16, 16});
  EXPECT_THROW(render(scene_from({{"screen", "nope"}})), std::invalid_argument);
  EXPECT_THROW(render(scene_from({{"screen", "sample"}, {"fixture", "nope"}})), std::invalid_argument);
}
#endif

}  // namespace
}  // namespace nexiq
