cmake_minimum_required(VERSION 3.24)
project(TyrothUI LANGUAGES CXX)
include(CTest)

find_package(Qt6 6.12.1 EXACT REQUIRED COMPONENTS Quick QuickControls2 Test Svg)

set(CMAKE_AUTOMOC ON)
set(CMAKE_AUTORCC ON)
add_executable(tyroth_ui_preview
    ../tests/windows_ui_smoke.cpp
    ../apps/windows/resources.qrc
)
target_compile_features(tyroth_ui_preview PRIVATE cxx_std_20)
if(MSVC)
    target_compile_options(tyroth_ui_preview PRIVATE /utf-8)
endif()
target_link_libraries(tyroth_ui_preview PRIVATE Qt6::Quick Qt6::QuickControls2 Qt6::Test Qt6::Svg)
if(BUILD_TESTING)
    add_test(NAME tyroth_ui_preview COMMAND tyroth_ui_preview)
    set_tests_properties(tyroth_ui_preview PROPERTIES
        ENVIRONMENT "QT_QPA_PLATFORM=offscreen;QT_QUICK_BACKEND=software" TIMEOUT 90)
endif()
